package main

import (
	"context"
	"crypto/ed25519"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/0xmhha/nu-54v-dk-toy/products/p09-travel-ai/internal/places"
	"github.com/0xmhha/nu-54v-dk-toy/products/p09-travel-ai/internal/records"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func startEscalationWorkers(
	ctx context.Context,
	svc *records.Service,
	dispatchInterval, replyInterval time.Duration,
) *sync.WaitGroup {
	wg := &sync.WaitGroup{}
	if svc == nil || !svc.HasEscalationClient() {
		return wg
	}
	if dispatchInterval <= 0 {
		dispatchInterval = 5 * time.Second
	}
	if replyInterval <= 0 {
		replyInterval = 5 * time.Second
	}

	wg.Add(2)
	go func() {
		defer wg.Done()
		ticker := time.NewTicker(dispatchInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				tickCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
				_, _ = svc.DispatchPendingEscalations(tickCtx, 20)
				cancel()
			}
		}
	}()
	go func() {
		defer wg.Done()
		ticker := time.NewTicker(replyInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				tickCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
				_, _ = svc.SyncOperatorReplies(tickCtx)
				cancel()
			}
		}
	}()
	return wg
}

func firstNonEmptyEnv(keys ...string) string {
	for _, k := range keys {
		if v := strings.TrimSpace(os.Getenv(k)); v != "" {
			return v
		}
	}
	return ""
}

func run() error {
	devMode := flag.Bool("dev", false, "run fail-closed loopback-only dev mode (no Postgres)")
	addr := flag.String("listen", "", "listener address (default 127.0.0.1:8099, or 127.0.0.1:8091 in --dev)")
	p05URL := flag.String("p05-url", "", "P05 opsd base URL for --dev escalation & reply sync")
	hmacKeyFlag := flag.String("hmac-key", "", "HMAC shared secret (raw UTF-8, base64:..., or 0600 file path) for --dev")
	cert := flag.String("cert", "", "server certificate PEM")
	key := flag.String("key", "", "server private key PEM")
	root := flag.String("client-ca", "", "independently approved private travel client CA PEM")
	grantFile := flag.String("grants", "", "certificate DER SHA-256 mapped to P09-only grants")
	flag.Parse()

	if *devMode || strings.TrimSpace(os.Getenv("P09_DEV_MODE")) == "1" {
		listen := strings.TrimSpace(*addr)
		if listen == "" {
			listen = defaultDevListenAddr
		}
		targetP05 := strings.TrimSpace(*p05URL)
		if targetP05 == "" {
			targetP05 = firstNonEmptyEnv("P05_OPS_INTERNAL_URL")
		}
		if targetP05 == "" {
			targetP05 = defaultDevP05URL
		}
		secretSpec := strings.TrimSpace(*hmacKeyFlag)
		if secretSpec == "" {
			secretSpec = firstNonEmptyEnv("P09_P05_HMAC_KEY", "P09_SUPPORT_ESCALATION_HMAC_KEY")
		}
		if secretSpec == "" {
			secretSpec = defaultDevHMACSecret
		}
		return serveDevMode(DevConfig{
			ListenAddr:        listen,
			P05URL:            targetP05,
			HMACKeySpec:       secretSpec,
			DispatchInterval:  1 * time.Second,
			ReplySyncInterval: 1 * time.Second,
		})
	}

	listenAddr := strings.TrimSpace(*addr)
	if listenAddr == "" {
		listenAddr = "127.0.0.1:8099"
	}
	database := os.Getenv("P09_PRIVATE_DATABASE_URL")
	if *cert == "" || *key == "" || *root == "" || *grantFile == "" {
		return errors.New("private travel database, TLS identity, client authority and grants are required")
	}
	clientCA, err := os.ReadFile(*root)
	if err != nil {
		return errors.New("cannot read approved private travel client CA")
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(clientCA) {
		return errors.New("invalid private travel client CA")
	}
	grants, err := records.GrantFile(*grantFile).Read()
	if err != nil {
		return errors.New("invalid private travel grants")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	mux := http.NewServeMux()
	var handler http.Handler = mux
	var activeService *records.Service
	if os.Getenv("P09_RESTORE_QUARANTINE") == "true" {
		encoded, err := os.ReadFile(os.Getenv("P09_RESTORE_JOURNAL_KEY"))
		if err != nil {
			return errors.New("restore journal public key unavailable")
		}
		key, err := base64.StdEncoding.Strict().DecodeString(strings.TrimSpace(string(encoded)))
		if err != nil {
			return errors.New("restore journal public key invalid")
		}
		applier, err := records.OpenApplier(ctx, os.Getenv("P09_RESTORE_DATABASE_URL"),
			os.Getenv("P09_RESTORE_NAMESPACE"), os.Getenv("P09_RESTORE_HIGH_WATER"), ed25519.PublicKey(key), grants)
		if err != nil {
			return err
		}
		defer applier.Close()
		applier.UseGrantFile(*grantFile)
		applier.Register(mux)
	} else {
		service, err := records.Open(ctx, database, grants)
		if err != nil {
			return err
		}
		defer service.Close()
		service.UseGrantFile(*grantFile, false)
		if trustFile := os.Getenv("P09_VISIT_TRUST"); trustFile != "" {
			data, err := os.ReadFile(trustFile)
			if err != nil {
				return errors.New("visit trust unavailable")
			}
			var trust map[string]records.VisitIssuer
			if len(data) > 1<<20 || json.Unmarshal(data, &trust) != nil {
				return errors.New("invalid visit trust")
			}
			if err := service.EnableVisitIngest(ctx, os.Getenv("P09_VISIT_DATABASE_URL"), trust); err != nil {
				return err
			}
		}
		if signingKey := os.Getenv("P09_BENEFIT_SIGNING_KEY"); signingKey != "" {
			key, err := records.LoadKey(signingKey)
			if err != nil {
				return err
			}
			err = service.EnableBenefitIssuer(ctx, os.Getenv("P09_BENEFIT_DATABASE_URL"), key)
			clear(key)
			if err != nil {
				return err
			}
		}
		if keyPath := os.Getenv("P09_CONTENT_KEY"); keyPath != "" {
			info, err := os.Stat(keyPath)
			if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0o077 != 0 {
				return errors.New("private record key file required")
			}
			blob, err := os.ReadFile(keyPath)
			if err != nil {
				return errors.New("content key unavailable")
			}
			key, err := base64.StdEncoding.Strict().DecodeString(strings.TrimSpace(string(blob)))
			clear(blob)
			if err != nil {
				return errors.New("content key invalid")
			}
			err = service.EnableVault(key)
			clear(key)
			if err != nil {
				return err
			}
		}
		if reviewKey := os.Getenv("P09_REVIEW_KEY"); reviewKey != "" {
			key, err := records.LoadKey(reviewKey)
			if err != nil {
				return err
			}
			err = service.EnableReviewKey(key)
			clear(key)
			if err != nil {
				return err
			}
		}
		if catalogDB := os.Getenv("P09_APPROVED_CATALOG_DATABASE_URL"); catalogDB != "" {
			keyText, err := os.ReadFile(os.Getenv("P09_APPROVED_CATALOG_TRUST_KEY"))
			if err != nil {
				return errors.New("approved public catalog anchor required")
			}
			key, err := hex.DecodeString(strings.TrimSpace(string(keyText)))
			if err != nil || len(key) != ed25519.PublicKeySize {
				return errors.New("invalid public catalog anchor")
			}
			catalog, err := places.Connect(ctx, catalogDB, false)
			if err != nil {
				return err
			}
			defer catalog.Close()
			service.EnableCatalog(func(ctx context.Context) (places.Catalog, error) {
				return catalog.Published(ctx, ed25519.PublicKey(key))
			})
		}
		if localEndpoint := os.Getenv("P09_LOCAL_AI_ENDPOINT"); localEndpoint != "" {
			ranker, err := records.OpenLocalRanker(localEndpoint, os.Getenv("P09_LOCAL_AI_MODEL"))
			if err != nil {
				return err
			}
			service.EnableLocalRanker(ranker)
		}
		openAIClient, err := records.OpenAIClientFromEnv()
		if err != nil {
			return err
		}
		if openAIClient != nil {
			service.EnableOpenAI(openAIClient)
			log.Printf("recordsd openai_enabled=true model=%s", openAIClient.Model())
		} else {
			log.Printf("recordsd openai_enabled=false mode=fallback")
		}
		if endpoint := os.Getenv("P09_BENEFIT_STATUS_ENDPOINT"); endpoint != "" {
			err := service.EnableBenefitReader(endpoint, os.Getenv("P09_BENEFIT_STATUS_CA"),
				os.Getenv("P09_BENEFIT_STATUS_CERT"), os.Getenv("P09_BENEFIT_STATUS_KEY"))
			if err != nil {
				return err
			}
		}
		escalationEndpoint := strings.TrimSpace(os.Getenv("P09_SUPPORT_ESCALATION_ENDPOINT"))
		if escalationEndpoint == "" {
			if opsBase := strings.TrimSpace(os.Getenv("P05_OPS_INTERNAL_URL")); opsBase != "" {
				escalationEndpoint = strings.TrimRight(opsBase, "/") + "/v2/internal/support/escalate"
			}
		}
		if escalationEndpoint != "" {
			hmacSpec := firstNonEmptyEnv("P09_SUPPORT_ESCALATION_HMAC_KEY", "P09_P05_HMAC_KEY")
			hmacKey, err := records.LoadHMACSecret(hmacSpec, 32)
			if err != nil {
				return err
			}
			var escalationHTTP *http.Client
			if escCA := os.Getenv("P09_SUPPORT_ESCALATION_CA"); escCA != "" {
				caPEM, err := os.ReadFile(escCA)
				escRoots := x509.NewCertPool()
				if err != nil || !escRoots.AppendCertsFromPEM(caPEM) {
					clear(hmacKey)
					return errors.New("P05 support escalation CA unavailable")
				}
				tlsCfg := &tls.Config{MinVersion: tls.VersionTLS13, RootCAs: escRoots}
				if escCert := os.Getenv("P09_SUPPORT_ESCALATION_CERT"); escCert != "" {
					pair, err := tls.LoadX509KeyPair(escCert, os.Getenv("P09_SUPPORT_ESCALATION_KEY"))
					if err != nil {
						clear(hmacKey)
						return errors.New("P05 support escalation client identity unavailable")
					}
					tlsCfg.Certificates = []tls.Certificate{pair}
				}
				escalationHTTP = &http.Client{
					Timeout:       4 * time.Second,
					Transport:     &http.Transport{TLSClientConfig: tlsCfg},
					CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
				}
			}
			err = service.EnableSupportEscalation(escalationEndpoint, hmacKey, escalationHTTP)
			clear(hmacKey)
			if err != nil {
				return err
			}
		}
		service.Register(mux)
		guard, err := service.RestorePublication(ctx, records.RestorePublicationConfig{
			ControlDSN:      os.Getenv("P09_RECOVERY_DATABASE_URL"),
			ErasureGuardDSN: os.Getenv("P09_LIVE_ERASURE_GUARD_DATABASE_URL"),
			Scope:           os.Getenv("P09_RECOVERY_SCOPE"), Manifest: os.Getenv("P09_RECOVERY_MANIFEST"),
		})
		if err != nil {
			return err
		}
		defer guard.Close()
		handler = guard.Handler(mux)
		activeService = service
	}

	runCtx, stopSignals := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stopSignals()

	workerCtx, cancelWorkers := context.WithCancel(runCtx)
	workersWG := startEscalationWorkers(workerCtx, activeService, 5*time.Second, 5*time.Second)
	defer func() {
		cancelWorkers()
		workersWG.Wait()
	}()

	srv := &http.Server{
		Addr:              listenAddr,
		Handler:           handler,
		ReadTimeout:       5 * time.Second,
		ReadHeaderTimeout: 3 * time.Second,
		WriteTimeout:      20 * time.Second,
		TLSConfig:         &tls.Config{MinVersion: tls.VersionTLS13, ClientAuth: tls.RequireAndVerifyClientCert, ClientCAs: roots},
	}

	errCh := make(chan error, 1)
	go func() {
		errCh <- srv.ListenAndServeTLS(*cert, *key)
	}()

	select {
	case <-runCtx.Done():
		shutCtx, shutCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer shutCancel()
		_ = srv.Shutdown(shutCtx)
		return nil
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}
}
