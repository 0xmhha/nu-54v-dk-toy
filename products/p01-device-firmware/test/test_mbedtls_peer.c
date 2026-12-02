/* Exercise the board TLS adapter on streams without requiring BLE hardware. */
#include "device_tls_v2.h"
#include "nu54_install.h"
#include <mbedtls/net_sockets.h>
#include <psa/crypto.h>
#include <signal.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/socket.h>
#include <time.h>
#include <unistd.h>

#define REQUIRE(expr) do { \
	if (!(expr)) { fprintf(stderr, "failed: %s at %d\n", #expr, __LINE__); exit(1); } \
} while (0)

struct identity {
	mbedtls_x509_crt certificate;
	mbedtls_pk_context key;
};

static void load(struct identity *identity, const char *name)
{
	char path[64];
	mbedtls_x509_crt_init(&identity->certificate);
	mbedtls_pk_init(&identity->key);
	snprintf(path, sizeof(path), "%s.crt", name);
	REQUIRE(mbedtls_x509_crt_parse_file(&identity->certificate, path) == 0);
	snprintf(path, sizeof(path), "%s.key", name);
	REQUIRE(mbedtls_pk_parse_keyfile(&identity->key, path, NULL) == 0);
}

static void unload(struct identity *identity)
{
	mbedtls_pk_free(&identity->key);
	mbedtls_x509_crt_free(&identity->certificate);
}

static int sha256(const uint8_t *data, size_t length, uint8_t digest[32])
{
	size_t written = 0;
	return (psa_hash_compute(PSA_ALG_SHA_256, data, length, digest, 32, &written) == PSA_SUCCESS &&
		written == 32) ? 0 : -1;
}

/* `now` is the board's time when it binds the session. `validity`, when given, asks for the
 * period of the peer's certificates and lets one through that is not valid yet at `now`. */
static void exchange_at(mbedtls_x509_crt *ca, struct identity *board, struct identity *peer,
			const struct identity *pin, nu54_v2_profile route, bool expected, uint8_t epoch[16],
			uint64_t now, device_tls_v2_validity *validity)
{
	device_tls_v2_profile profile;
	REQUIRE(device_tls_v2_configure(&profile, route, ca, &board->certificate, &board->key) == 0);
	mbedtls_ssl_config config;
	mbedtls_ssl_config_init(&config);
	REQUIRE(mbedtls_ssl_config_defaults(&config, MBEDTLS_SSL_IS_CLIENT, MBEDTLS_SSL_TRANSPORT_STREAM,
					    MBEDTLS_SSL_PRESET_DEFAULT) == 0);
	mbedtls_ssl_conf_min_tls_version(&config, MBEDTLS_SSL_VERSION_TLS1_3);
	mbedtls_ssl_conf_max_tls_version(&config, MBEDTLS_SSL_VERSION_TLS1_3);
	mbedtls_ssl_conf_authmode(&config, MBEDTLS_SSL_VERIFY_REQUIRED);
	mbedtls_ssl_conf_ca_chain(&config, ca, NULL);
	REQUIRE(mbedtls_ssl_conf_own_cert(&config, &peer->certificate, &peer->key) == 0);
	const char *alpn[] = {nu54_v2_alpn(route), NULL};
	REQUIRE(mbedtls_ssl_conf_alpn_protocols(&config, alpn) == 0);

	int sockets[2];
	REQUIRE(socketpair(AF_UNIX, SOCK_STREAM, 0, sockets) == 0);
	mbedtls_net_context server_socket = {.fd = sockets[0]}, client_socket = {.fd = sockets[1]};
	mbedtls_ssl_context server;
	mbedtls_ssl_context client;
	mbedtls_ssl_init(&server);
	mbedtls_ssl_init(&client);
	REQUIRE(mbedtls_ssl_setup(&server, &profile.config) == 0);
	REQUIRE(mbedtls_ssl_setup(&client, &config) == 0);
	REQUIRE(mbedtls_ssl_set_hostname(&client, NULL) == 0);
	mbedtls_ssl_set_bio(&server, &server_socket, mbedtls_net_send, mbedtls_net_recv, NULL);
	mbedtls_ssl_set_bio(&client, &client_socket, mbedtls_net_send, mbedtls_net_recv, NULL);
	REQUIRE(mbedtls_net_set_nonblock(&server_socket) == 0);
	REQUIRE(mbedtls_net_set_nonblock(&client_socket) == 0);
	int result_server = MBEDTLS_ERR_SSL_WANT_READ;
	int result_client = MBEDTLS_ERR_SSL_WANT_READ;
	for (unsigned i = 0; i < 100 && (result_server || result_client); ++i) {
		if (result_server) result_server = mbedtls_ssl_handshake(&server);
		if (result_client) result_client = mbedtls_ssl_handshake(&client);
		REQUIRE(result_server == 0 || result_server == MBEDTLS_ERR_SSL_WANT_READ || result_server == MBEDTLS_ERR_SSL_WANT_WRITE);
		REQUIRE(result_client == 0 || result_client == MBEDTLS_ERR_SSL_WANT_READ || result_client == MBEDTLS_ERR_SSL_WANT_WRITE);
	}
	REQUIRE(result_server == 0 && result_client == 0);
	const mbedtls_x509_crt *board_cert = mbedtls_ssl_get_peer_cert(&client);
	REQUIRE(mbedtls_ssl_get_verify_result(&client) == 0 && board_cert &&
		board_cert->pk_raw.len == board->certificate.pk_raw.len &&
		memcmp(board_cert->pk_raw.p, board->certificate.pk_raw.p, board_cert->pk_raw.len) == 0);

	/* Without a pin the session is bound to no particular peer, as the recovery session is. */
	uint8_t pinned[32];
	const uint8_t *peer_pin = pin ? pinned : NULL;
	if (pin) REQUIRE(sha256(pin->certificate.pk_raw.p, pin->certificate.pk_raw.len, pinned) == 0);
	nu54_v2_journal_entry entries[4] = {0};
	nu54_v2_journal journal = {.entries = entries, .capacity = 4, .sha256 = sha256};
	nu54_v2_link link;
	int result = device_tls_v2_bind(&server, &link, route, peer_pin, &journal, now, validity);
	REQUIRE((result == 0) == expected);
	if (expected) {
		REQUIRE(mbedtls_ssl_export_keying_material(&client, epoch, NU54_V2_EPOCH_SIZE,
			NU54_V2_EXPORTER_LABEL, strlen(NU54_V2_EXPORTER_LABEL),
			(const unsigned char *)alpn[0], strlen(alpn[0]), 1) == 0);
		REQUIRE(memcmp(link.epoch, epoch, NU54_V2_EPOCH_SIZE) == 0);
	}
	mbedtls_ssl_free(&client);
	mbedtls_ssl_free(&server);
	mbedtls_ssl_config_free(&config);
	mbedtls_ssl_config_free(&profile.config);
	mbedtls_net_free(&client_socket);
	mbedtls_net_free(&server_socket);
}

static void exchange(mbedtls_x509_crt *ca, struct identity *board, struct identity *peer,
		     const struct identity *pin, nu54_v2_profile route, bool expected, uint8_t epoch[16])
{
	exchange_at(ca, board, peer, pin, route, expected, epoch, (uint64_t)time(NULL), NULL);
}

#define HANDSHAKE_FAILED (-2)
/* How the last attempt's handshake ended on each side: 0, or the Mbed TLS result it stopped at. */
static int last_server, last_client;

/* One connection where either side may fail. `chain` and `key` are what the client presents (none
 * when `chain` is NULL), `trust` is the CA the client checks the board against. Returns
 * HANDSHAKE_FAILED when the handshake does not complete, else the board's bind result, and then
 * also checks that the client authenticated the board's own certificate against `trust`. */
static int attempt(mbedtls_x509_crt *ca, struct identity *board, mbedtls_x509_crt *chain, mbedtls_pk_context *key,
		   mbedtls_x509_crt *trust, const mbedtls_x509_crt *pin, nu54_v2_profile route, uint8_t identity[32])
{
	device_tls_v2_profile profile;
	REQUIRE(device_tls_v2_configure(&profile, route, ca, &board->certificate, &board->key) == 0);
	mbedtls_ssl_config config;
	mbedtls_ssl_config_init(&config);
	REQUIRE(mbedtls_ssl_config_defaults(&config, MBEDTLS_SSL_IS_CLIENT, MBEDTLS_SSL_TRANSPORT_STREAM,
					    MBEDTLS_SSL_PRESET_DEFAULT) == 0);
	mbedtls_ssl_conf_min_tls_version(&config, MBEDTLS_SSL_VERSION_TLS1_3);
	mbedtls_ssl_conf_max_tls_version(&config, MBEDTLS_SSL_VERSION_TLS1_3);
	mbedtls_ssl_conf_authmode(&config, MBEDTLS_SSL_VERIFY_REQUIRED);
	mbedtls_ssl_conf_ca_chain(&config, trust, NULL);
	if (chain) REQUIRE(mbedtls_ssl_conf_own_cert(&config, chain, key) == 0);
	const char *alpn[] = {nu54_v2_alpn(route), NULL};
	REQUIRE(mbedtls_ssl_conf_alpn_protocols(&config, alpn) == 0);

	int sockets[2];
	REQUIRE(socketpair(AF_UNIX, SOCK_STREAM, 0, sockets) == 0);
	mbedtls_net_context server_socket = {.fd = sockets[0]}, client_socket = {.fd = sockets[1]};
	mbedtls_ssl_context server, client;
	mbedtls_ssl_init(&server);
	mbedtls_ssl_init(&client);
	REQUIRE(mbedtls_ssl_setup(&server, &profile.config) == 0);
	REQUIRE(mbedtls_ssl_setup(&client, &config) == 0);
	REQUIRE(mbedtls_ssl_set_hostname(&client, NULL) == 0);
	mbedtls_ssl_set_bio(&server, &server_socket, mbedtls_net_send, mbedtls_net_recv, NULL);
	mbedtls_ssl_set_bio(&client, &client_socket, mbedtls_net_send, mbedtls_net_recv, NULL);
	REQUIRE(mbedtls_net_set_nonblock(&server_socket) == 0);
	REQUIRE(mbedtls_net_set_nonblock(&client_socket) == 0);
	int result_server = MBEDTLS_ERR_SSL_WANT_READ, result_client = MBEDTLS_ERR_SSL_WANT_READ;
	bool waiting = true;
	for (unsigned i = 0; i < 100 && waiting; ++i) {
		if (result_server) result_server = mbedtls_ssl_handshake(&server);
		if (result_client) result_client = mbedtls_ssl_handshake(&client);
		const bool server_waits = result_server == MBEDTLS_ERR_SSL_WANT_READ || result_server == MBEDTLS_ERR_SSL_WANT_WRITE;
		const bool client_waits = result_client == MBEDTLS_ERR_SSL_WANT_READ || result_client == MBEDTLS_ERR_SSL_WANT_WRITE;
		waiting = (result_server || result_client) && (server_waits || !result_server) && (client_waits || !result_client);
	}
	last_server = result_server;
	last_client = result_client;
	int result = HANDSHAKE_FAILED;
	if (!result_server && !result_client) {
		/* (e) The app's side is untouched: it requires the board's certificate to chain to its CA. */
		const mbedtls_x509_crt *board_cert = mbedtls_ssl_get_peer_cert(&client);
		REQUIRE(mbedtls_ssl_get_verify_result(&client) == 0 && board_cert &&
			board_cert->raw.len == board->certificate.raw.len &&
			memcmp(board_cert->raw.p, board->certificate.raw.p, board_cert->raw.len) == 0);
		uint8_t pinned[32];
		if (pin) REQUIRE(sha256(pin->pk_raw.p, pin->pk_raw.len, pinned) == 0);
		nu54_v2_journal_entry entries[4] = {0};
		nu54_v2_journal journal = {.entries = entries, .capacity = 4, .sha256 = sha256};
		nu54_v2_link link;
		result = device_tls_v2_bind(&server, &link, route, pin ? pinned : NULL, &journal, (uint64_t)time(NULL), NULL);
		if (!result) memcpy(identity, link.peer_identity, 32);
	}
	mbedtls_ssl_free(&client);
	mbedtls_ssl_free(&server);
	mbedtls_ssl_config_free(&config);
	mbedtls_ssl_config_free(&profile.config);
	mbedtls_net_free(&client_socket);
	mbedtls_net_free(&server_socket);
	return result;
}

/* The board's pin for a certificate: SHA-256 of its SubjectPublicKeyInfo. */
static void require_identity(const uint8_t identity[32], const mbedtls_x509_crt *certificate)
{
	uint8_t expected[32];
	REQUIRE(sha256(certificate->pk_raw.p, certificate->pk_raw.len, expected) == 0);
	REQUIRE(memcmp(identity, expected, 32) == 0);
}

int main(void)
{
	signal(SIGPIPE, SIG_IGN);
	alarm(15);
	REQUIRE(psa_crypto_init() == PSA_SUCCESS);
	mbedtls_x509_crt ca;
	mbedtls_x509_crt_init(&ca);
	REQUIRE(mbedtls_x509_crt_parse_file(&ca, "ca.crt") == 0);
	struct identity board, owner, terminal;
	load(&board, "board");
	load(&owner, "owner");
	load(&terminal, "terminal");
	uint8_t first[16], second[16];
	exchange(&ca, &board, &owner, &owner, NU54_V2_MANAGEMENT, true, first);
	exchange(&ca, &board, &owner, &owner, NU54_V2_MANAGEMENT, true, second);
	REQUIRE(memcmp(first, second, sizeof(first)) != 0);
	exchange(&ca, &board, &terminal, &terminal, NU54_V2_PAYMENT, true, second);
	exchange(&ca, &board, &terminal, &terminal, NU54_V2_MANAGEMENT, false, second);
	exchange(&ca, &board, &owner, &terminal, NU54_V2_MANAGEMENT, false, second);

	/* A board that was without power is behind the calendar: the certificates were issued a few
	 * seconds ago, and its clock says an hour ago. Such a certificate is refused, unless the
	 * caller asks for the period, which only the pinned owner's session does. */
	const uint64_t today = (uint64_t)time(NULL), late = today - 3600, far = today + 3 * 86400;
	device_tls_v2_validity period = {0};
	exchange_at(&ca, &board, &owner, &owner, NU54_V2_MANAGEMENT, false, second, late, NULL);
	exchange_at(&ca, &board, &owner, &owner, NU54_V2_MANAGEMENT, true, second, late, &period);
	REQUIRE(period.from > late && period.from <= today && period.until > today && period.until <= today + 86400);
	REQUIRE(nu54_install_certificate_window(period.from, period.until, late) == NU54_CERTIFICATE_EARLY);
	/* With a clock that is right the same call reports the same period. */
	period = (device_tls_v2_validity){0};
	exchange_at(&ca, &board, &owner, &owner, NU54_V2_MANAGEMENT, true, second, today, &period);
	REQUIRE(nu54_install_certificate_window(period.from, period.until, today) == NU54_CERTIFICATE_CURRENT);
	/* A certificate that has ended is refused either way, and so are another key and the payment route. */
	exchange_at(&ca, &board, &owner, &owner, NU54_V2_MANAGEMENT, false, second, far, NULL);
	exchange_at(&ca, &board, &owner, &owner, NU54_V2_MANAGEMENT, false, second, far, &period);
	exchange_at(&ca, &board, &owner, &terminal, NU54_V2_MANAGEMENT, false, second, late, &period);
	exchange_at(&ca, &board, &terminal, &terminal, NU54_V2_PAYMENT, false, second, late, &period);
	exchange_at(&ca, &board, &terminal, &terminal, NU54_V2_PAYMENT, false, second, today, &period);
	exchange_at(&ca, &board, &terminal, &terminal, NU54_V2_PAYMENT, false, second, late, NULL);
	/* Without a pinned peer the period is never asked for: that is refused whole, also with a
	 * certificate that is valid, and a certificate that is not valid yet is refused as always. */
	exchange_at(&ca, &board, &owner, NULL, NU54_V2_MANAGEMENT, true, second, today, NULL);
	exchange_at(&ca, &board, &owner, NULL, NU54_V2_MANAGEMENT, false, second, today, &period);
	exchange_at(&ca, &board, &owner, NULL, NU54_V2_MANAGEMENT, false, second, late, &period);
	exchange_at(&ca, &board, &owner, NULL, NU54_V2_MANAGEMENT, false, second, late, NULL);
	exchange_at(&ca, &board, &owner, NULL, NU54_V2_MANAGEMENT, false, second, far, NULL);
	/* ---- The management route with VERIFY_OPTIONAL (board-held-enrollment.md 4.2) ---- */
	struct identity self, other, self_terminal, self_server, rogue_owner, forged_owner, self_chain, bad_signature;
	load(&self, "selfowner");
	load(&other, "selfowner2");
	load(&self_terminal, "selfterminal");
	load(&self_server, "selfserver");
	load(&rogue_owner, "rogueowner");
	load(&forged_owner, "forgedowner");
	load(&self_chain, "selfchain");
	load(&bad_signature, "badsig");
	mbedtls_x509_crt rogue_ca;
	mbedtls_x509_crt_init(&rogue_ca);
	REQUIRE(mbedtls_x509_crt_parse_file(&rogue_ca, "rogueca.crt") == 0);
	REQUIRE(self_chain.certificate.next != NULL);
	uint8_t identity[32];
	const nu54_v2_profile M = NU54_V2_MANAGEMENT;

	/* A phone's self-signed owner certificate opens the unpinned session, bound to its own key, and the
	 * session pinned to that key. The CA-issued owner still gets in as before. */
	REQUIRE(attempt(&ca, &board, &self.certificate, &self.key, &ca, NULL, M, identity) == 0);
	require_identity(identity, &self.certificate);
	REQUIRE(attempt(&ca, &board, &self.certificate, &self.key, &ca, &self.certificate, M, identity) == 0);
	REQUIRE(attempt(&ca, &board, &owner.certificate, &owner.key, &ca, &owner.certificate, M, identity) == 0);
	require_identity(identity, &owner.certificate);

	/* (a) The certificate of one key with the CertificateVerify of another: the handshake fails on the
	 * board, for a self-signed and for a CA-issued certificate alike. */
	REQUIRE(attempt(&ca, &board, &self.certificate, &other.key, &ca, NULL, M, identity) == HANDSHAKE_FAILED);
	REQUIRE(last_server == MBEDTLS_ERR_SSL_HANDSHAKE_FAILURE); /* ssl_tls13_parse_certificate_verify */
	REQUIRE(attempt(&ca, &board, &owner.certificate, &self.key, &ca, NULL, M, identity) == HANDSHAKE_FAILED);
	REQUIRE(last_server == MBEDTLS_ERR_SSL_HANDSHAKE_FAILURE);

	/* (b) No certificate: the optional handshake completes, and the bind refuses the session, with
	 * and without a pin. */
	REQUIRE(attempt(&ca, &board, NULL, NULL, &ca, NULL, M, identity) == -1);
	REQUIRE(last_server == 0 && last_client == 0);
	REQUIRE(attempt(&ca, &board, NULL, NULL, &ca, &owner.certificate, M, identity) == -1);

	/* (c) Outside the CA and not a self-signed owner certificate: refused after the handshake. */
	REQUIRE(attempt(&ca, &board, &rogue_owner.certificate, &rogue_owner.key, &ca, NULL, M, identity) == -1);
	REQUIRE(attempt(&ca, &board, &forged_owner.certificate, &forged_owner.key, &ca, NULL, M, identity) == -1);
	REQUIRE(attempt(&ca, &board, &self_chain.certificate, &self_chain.key, &ca, NULL, M, identity) == -1);
	REQUIRE(attempt(&ca, &board, &bad_signature.certificate, &bad_signature.key, &ca, NULL, M, identity) == -1);
	REQUIRE(attempt(&ca, &board, &self_terminal.certificate, &self_terminal.key, &ca, NULL, M, identity) == -1);
	REQUIRE(attempt(&ca, &board, &self_server.certificate, &self_server.key, &ca, NULL, M, identity) == -1);
	/* A self-signed owner of another curve: a phone key is P-256. */
	struct identity p384;
	load(&p384, "selfp384");
	REQUIRE(attempt(&ca, &board, &p384.certificate, &p384.key, &ca, NULL, M, identity) == -1);
	unload(&p384);

	/* (d) Once a key is pinned, another self-signed phone, the CA-issued owner and the pinned phone's
	 * certificate with another key's proof are all refused. */
	REQUIRE(attempt(&ca, &board, &other.certificate, &other.key, &ca, &self.certificate, M, identity) == -1);
	REQUIRE(attempt(&ca, &board, &owner.certificate, &owner.key, &ca, &self.certificate, M, identity) == -1);
	REQUIRE(attempt(&ca, &board, &self.certificate, &self.key, &ca, &owner.certificate, M, identity) == -1);
	REQUIRE(attempt(&ca, &board, &self.certificate, &other.key, &ca, &self.certificate, M, identity) == HANDSHAKE_FAILED);

	/* The payment route still requires the CA: a self-signed terminal and a client without a
	 * certificate fail the handshake, the CA-issued terminal gets in. */
	REQUIRE(attempt(&ca, &board, &self_terminal.certificate, &self_terminal.key, &ca, NULL, NU54_V2_PAYMENT, identity) ==
		HANDSHAKE_FAILED);
	REQUIRE(attempt(&ca, &board, NULL, NULL, &ca, &terminal.certificate, NU54_V2_PAYMENT, identity) == HANDSHAKE_FAILED);
	REQUIRE(attempt(&ca, &board, &terminal.certificate, &terminal.key, &ca, &terminal.certificate, NU54_V2_PAYMENT,
			identity) == 0);

	/* (e) A client that trusts another CA does not accept the board. */
	REQUIRE(attempt(&ca, &board, &self.certificate, &self.key, &rogue_ca, NULL, M, identity) == HANDSHAKE_FAILED);
	REQUIRE(last_client == MBEDTLS_ERR_X509_CERT_VERIFY_FAILED);
	REQUIRE(attempt(&ca, &board, &owner.certificate, &owner.key, &rogue_ca, NULL, M, identity) == HANDSHAKE_FAILED);

	mbedtls_x509_crt_free(&rogue_ca);
	unload(&bad_signature);
	unload(&self_chain);
	unload(&forged_owner);
	unload(&rogue_owner);
	unload(&self_server);
	unload(&self_terminal);
	unload(&other);
	unload(&self);
	puts("Management route with optional client verification: self-signed owner admitted and pinned; "
	     "wrong CertificateVerify key, no certificate, foreign or forged issuer, chain, bad self-signature, "
	     "wrong role or usage, and another key after pinning refused; payment and the board's own "
	     "authentication unchanged");
	unload(&terminal);
	unload(&owner);
	unload(&board);
	mbedtls_x509_crt_free(&ca);
	puts("Mbed TLS 4.1.2 authenticated board adapter accepted both roles and fresh exporters, rejected wrong role and pin, "
	     "and took a certificate that is not valid yet only where its period was asked for");
}
