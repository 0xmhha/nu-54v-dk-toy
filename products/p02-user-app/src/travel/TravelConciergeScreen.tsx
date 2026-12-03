import React, {useCallback, useEffect, useRef, useState} from 'react';
import {Linking, Pressable, ScrollView, StyleSheet, Text, TextInput, View} from 'react-native';
import {Card, Chip, KitButton, Row} from '../ui/kit.tsx';
import {color, font, inputPlaceholder, radius, space, type} from '../ui/theme.ts';
import {activeConsentFor, makeTravelRequestUuid, type Consent, type Purpose} from './privateClient.ts';
import {
  ensureTravelConsent,
  formatProviderBadge,
  isUrgentEmergencyQuery,
  TravelV3Client,
  type ConciergeCategory,
  type ConciergeMessage,
  type ConciergeSession,
  type ConciergeSeverity,
  type EscalateConciergeResponse,
  type StructuredAction,
} from './travelV3Client.ts';
import {formatKSTTime} from './kstFormat.ts';

export type ConciergeOrderContext = {
  saleId?: string;
  branchId?: string;
  placeId?: string;
  orderRef?: string;
  bookingRef?: string;
  storeName?: string;
  escrowStage?: string;
};

export type TravelConciergeScreenProps = {
  client?: TravelV3Client;
  consentRevision?: number;
  consents?: Consent[];
  onGrantConsent?: (purpose: Purpose) => Promise<Consent | undefined>;
  initialLang?: 'ko' | 'en';
  linkedOrder?: ConciergeOrderContext;
  /** Interval in ms to poll GET /v1/private/concierge/sessions/{id} while escalated (0 disables auto-polling). */
  pollIntervalMs?: number;
  onNavigate?: (target: string) => void;
  onCallNumber?: (phone: string) => void;
  onBack?: () => void;
};

type QuickTopic = {
  category: ConciergeCategory;
  koLabel: string;
  enLabel: string;
  koPrompt: string;
  enPrompt: string;
};

const QUICK_TOPICS: QuickTopic[] = [
  {
    category: 'payment',
    koLabel: '결제 문의',
    enLabel: 'Payment',
    koPrompt: 'KRWC 결제가 진행 중인데 상태를 확인하고 싶어요.',
    enPrompt: 'My KRWC payment is still pending. How can I check its status?',
  },
  {
    category: 'kiosk',
    koLabel: '키오스크 오류',
    enLabel: 'Kiosk',
    koPrompt: '매장 키오스크 QR 스캔이 인식되지 않아요.',
    enPrompt: 'The store kiosk QR code is not scanning properly.',
  },
  {
    category: 'tax_refund',
    koLabel: '즉시 Tax-Free',
    enLabel: 'Tax-Free',
    koPrompt: '즉시 면세(Tax-Free) 공제가 적용되는 최소 금액과 절차를 알려주세요.',
    enPrompt: 'How does Instant Tax-Free deduction work and what is the minimum spend?',
  },
  {
    category: 'board_pin_lock',
    koLabel: '지갑 PIN 잠금',
    enLabel: 'Wallet Lock',
    koPrompt: '하드웨어 지갑 PIN이 잠겼어요. 남은 잔액 반환 방법을 알려주세요.',
    enPrompt: 'My hardware wallet PIN is locked. How can I return remaining funds?',
  },
  {
    category: 'booking',
    koLabel: '예약·취소',
    enLabel: 'Booking',
    koPrompt: '예약 시간 변경이나 취소 환불 조건을 확인하고 싶어요.',
    enPrompt: 'I need help checking my booking schedule or cancellation refund terms.',
  },
  {
    category: 'emergency',
    koLabel: '응급·분실',
    enLabel: 'Emergency',
    koPrompt: '응급 상황 또는 여권·지갑 분실 시 긴급 연락처와 대처 방법을 알려주세요.',
    enPrompt: 'Emergency help: lost passport or urgent assistance in Korea.',
  },
];

const EMERGENCY_HOTLINES = [
  {number: '112', koTitle: '경찰 신고', enTitle: 'Police Emergency', koDesc: '범죄·분실·긴급 치안 신고', enDesc: 'Crime, theft & urgent safety'},
  {number: '119', koTitle: '구급 · 소방', enTitle: 'Ambulance & Fire', koDesc: '응급의료·화재·구조 (외국어 통역 지원)', enDesc: 'Medical emergency, fire & rescue'},
  {number: '1330', koTitle: '한국관광안내 24시간', enTitle: 'Korea Travel Helpline 24h', koDesc: '관광 통역·분실물·불편 신고', enDesc: '24/7 multilingual tourist assistance'},
] as const;

function dispatchStateLabel(state: string, ko: boolean): string {
  if (state === 'acked') return ko ? '운영자 접수 완료' : 'Operator Acknowledged';
  if (state === 'sent') return ko ? '상담 큐 전달됨' : 'Dispatched to Queue';
  if (state === 'pending') return ko ? '전달 대기 중' : 'Pending Dispatch';
  if (state === 'failed') return ko ? '전달 재시도 필요' : 'Dispatch Retry Needed';
  return state;
}

export function TravelConciergeScreen({
  client: providedClient,
  consentRevision: explicitConsentRevision,
  consents: providedConsents,
  onGrantConsent,
  initialLang = 'ko',
  linkedOrder,
  pollIntervalMs = 5000,
  onNavigate,
  onCallNumber,
  onBack,
}: TravelConciergeScreenProps) {
  const [client] = useState(() => providedClient ?? new TravelV3Client());
  const [consents, setConsents] = useState<Consent[]>(providedConsents ?? []);
  const [consentsChecked, setConsentsChecked] = useState(providedConsents !== undefined);
  const [lang, setLang] = useState<'ko' | 'en'>(initialLang);
  const [attachOrder, setAttachOrder] = useState(Boolean(linkedOrder));
  const [session, setSession] = useState<ConciergeSession>();
  const [messages, setMessages] = useState<ConciergeMessage[]>([]);
  const [activeCategory, setActiveCategory] = useState<ConciergeCategory>('general');
  const [activeSeverity, setActiveSeverity] = useState<ConciergeSeverity>('low');
  const [lastPlaybook, setLastPlaybook] = useState('');
  const [lastProvider, setLastProvider] = useState('');
  const [recommendEscalate, setRecommendEscalate] = useState(false);
  const [escalation, setEscalation] = useState<EscalateConciergeResponse>();
  const [draft, setDraft] = useState('');
  const [busy, setBusy] = useState(false);
  const [refreshing, setRefreshing] = useState(false);
  const [errorText, setErrorText] = useState('');
  const mountedRef = useRef(true);

  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
    };
  }, []);

  useEffect(() => {
    if (providedConsents !== undefined) {
      setConsents(providedConsents);
      setConsentsChecked(true);
    }
  }, [providedConsents]);

  useEffect(() => {
    if (providedConsents !== undefined || typeof client.getConsents !== 'function') return;
    let active = true;
    client
      .getConsents()
      .then(list => {
        if (!active) return;
        setConsents(list);
        setConsentsChecked(true);
      })
      .catch(() => {
        // Leave unchecked when standalone mock does not expose /consents.
      });
    return () => {
      active = false;
    };
  }, [client, providedConsents]);

  const activeConciergeConsent = activeConsentFor(consents, 'concierge');
  const effectiveConsentRevision = explicitConsentRevision ?? activeConciergeConsent?.revision;
  const missingConsent = consentsChecked && effectiveConsentRevision === undefined;

  const ko = lang === 'ko';
  const showEmergencyBanner =
    activeCategory === 'emergency' ||
    activeSeverity === 'critical' ||
    isUrgentEmergencyQuery(draft) ||
    messages.some(m => m.role === 'user' && isUrgentEmergencyQuery(m.body));

  async function grantConciergeConsent(): Promise<void> {
    if (busy) return;
    setBusy(true);
    setErrorText('');
    try {
      let granted: Consent | undefined;
      if (onGrantConsent) {
        granted = await onGrantConsent('concierge');
      } else if (typeof client.grantConsent === 'function') {
        const prev = consents.find(c => c.purpose === 'concierge');
        granted = await ensureTravelConsent({
          client,
          purpose: 'concierge',
          current: prev,
          requestKey: makeTravelRequestUuid(),
        });
      }
      if (granted && mountedRef.current) {
        setConsents(prev => [...prev.filter(c => c.purpose !== granted!.purpose), granted!]);
        setConsentsChecked(true);
      }
    } catch {
      if (mountedRef.current) {
        setErrorText(ko ? '상담 동의를 저장하지 못했습니다. 다시 시도하세요.' : 'Could not grant concierge consent.');
      }
    } finally {
      if (mountedRef.current) setBusy(false);
    }
  }

  function dialNumber(phone: string) {
    const normalized = phone.trim().replace(/^tel:/i, '');
    if (!normalized) return;
    if (onCallNumber) {
      onCallNumber(normalized);
      return;
    }
    Linking.openURL(`tel:${normalized}`).catch(() => {});
  }

  const refreshSession = useCallback(
    async (sessionId: string): Promise<void> => {
      if (typeof client.getConciergeSession !== 'function') return;
      if (mountedRef.current) setRefreshing(true);
      try {
        const latest = await client.getConciergeSession(sessionId);
        if (!mountedRef.current) return;
        if (latest.session) setSession(latest.session);
        if (Array.isArray(latest.messages)) {
          setMessages(latest.messages);
        }
      } catch {
        // Keep existing transcript on transient refresh failure.
      } finally {
        if (mountedRef.current) setRefreshing(false);
      }
    },
    [client],
  );

  // Poll GET /v1/private/concierge/sessions/{id} while escalated so P05 operator replies appear live.
  const activeSessionId = session?.id;
  const isEscalated = session?.state === 'escalated' || Boolean(escalation);
  useEffect(() => {
    if (!activeSessionId || !isEscalated || pollIntervalMs <= 0) return;
    const timer = setInterval(() => {
      refreshSession(activeSessionId).catch(() => {});
    }, pollIntervalMs);
    return () => {
      clearInterval(timer);
    };
  }, [activeSessionId, isEscalated, pollIntervalMs, refreshSession]);

  async function ensureSession(categoryHint: ConciergeCategory, titleSeed: string): Promise<ConciergeSession> {
    if (session) return session;
    const context = attachOrder && linkedOrder ? linkedOrder : undefined;
    const created = await client.createConciergeSession({
      consentRevision: effectiveConsentRevision ?? 1,
      title: titleSeed.slice(0, 64) || (ko ? '실시간 여행 상담' : 'Travel Concierge'),
      category: categoryHint,
      severity: categoryHint === 'emergency' ? 'critical' : 'low',
      preferredLang: lang,
      ...(context?.saleId ? {linkedSaleId: context.saleId} : {}),
      ...(context?.branchId ? {linkedBranchId: context.branchId} : {}),
      ...(context?.placeId ? {linkedPlaceId: context.placeId} : {}),
      ...(context?.orderRef ? {linkedOrderRef: context.orderRef} : {}),
      ...(context?.bookingRef ? {linkedBookingRef: context.bookingRef} : {}),
    });
    setSession(created);
    return created;
  }

  async function sendText(body: string, categoryHint?: ConciergeCategory) {
    const trimmed = body.trim();
    if (!trimmed || busy) return;
    if (missingConsent) {
      setErrorText(ko ? '먼저 AI 실시간 상담 동의가 필요합니다.' : 'Concierge consent is required first.');
      return;
    }
    const inferredCategory: ConciergeCategory =
      categoryHint ?? (isUrgentEmergencyQuery(trimmed) ? 'emergency' : activeCategory);
    setActiveCategory(inferredCategory);
    if (inferredCategory === 'emergency') {
      setActiveSeverity('critical');
    }
    setBusy(true);
    setErrorText('');
    try {
      const currentSession = await ensureSession(inferredCategory, trimmed);
      const context = attachOrder && linkedOrder ? linkedOrder : undefined;
      const reply = await client.sendConciergeMessage({
        sessionId: currentSession.id,
        consentRevision: effectiveConsentRevision ?? 1,
        body: trimmed,
        preferredLang: lang,
        ...(context?.saleId ? {linkedSaleId: context.saleId} : {}),
        ...(context?.orderRef ? {linkedOrderRef: context.orderRef} : {}),
        ...(context?.bookingRef ? {linkedBookingRef: context.bookingRef} : {}),
      });
      setSession(reply.session);
      setActiveCategory(reply.category);
      setActiveSeverity(reply.severity);
      setLastPlaybook(reply.playbook);
      setLastProvider(reply.provider ?? '');
      setRecommendEscalate(reply.recommendEscalate);
      setMessages(prev => [...prev, reply.userMessage, reply.assistantMessage]);
      setDraft('');
    } catch {
      setErrorText(
        ko
          ? '상담 응답을 가져오지 못했습니다. 긴급한 경우 아래 운영자 상담 연결 또는 112/119/1330을 이용하세요.'
          : 'Could not reach concierge service. Use human operator escalation or call 112/119/1330 if urgent.',
      );
    } finally {
      setBusy(false);
    }
  }

  async function escalateToOperator(reasonOverride?: string) {
    if (busy) return;
    if (missingConsent) {
      setErrorText(ko ? '먼저 AI 실시간 상담 동의가 필요합니다.' : 'Concierge consent is required first.');
      return;
    }
    setBusy(true);
    setErrorText('');
    try {
      const titleSeed =
        reasonOverride ||
        draft.trim() ||
        messages[messages.length - 1]?.body ||
        (ko ? '운영자 실시간 상담 요청' : 'Human operator escalation request');
      const currentSession = await ensureSession(activeCategory, titleSeed);
      const result = await client.escalateConcierge({
        sessionId: currentSession.id,
        consentRevision: effectiveConsentRevision ?? 1,
        category: activeCategory,
        severity: activeCategory === 'emergency' ? 'critical' : activeSeverity === 'low' ? 'high' : activeSeverity,
        reason: titleSeed,
      });
      setEscalation(result);
      setSession(prev =>
        prev
          ? {
              ...prev,
              state: 'escalated',
              ...(result.ticketId ? {escalationTicketId: result.ticketId} : {}),
            }
          : prev,
      );
    } catch {
      setErrorText(
        ko
          ? '운영자 상담 연결에 실패했습니다. 잠시 후 다시 시도해 주세요.'
          : 'Could not connect to human operator queue. Please try again.',
      );
    } finally {
      setBusy(false);
    }
  }

  function handleStructuredAction(action: StructuredAction) {
    if (action.kind === 'call' && action.target) {
      dialNumber(action.target);
      return;
    }
    if (action.kind === 'escalate') {
      escalateToOperator(action.label).catch(() => {});
      return;
    }
    if (
      action.kind === 'open_screen' ||
      action.kind === 'check_order' ||
      action.kind === 'open_place' ||
      action.kind === 'open_recap' ||
      action.kind === 'open_map'
    ) {
      const target =
        action.kind === 'open_map'
          ? action.target || 'TravelMap'
          : action.kind === 'open_place' && action.target && !action.target.startsWith('place:')
            ? `place:${action.target}`
            : action.kind === 'open_recap'
              ? action.target && !action.target.toLowerCase().startsWith('recap')
                ? `recap:${action.target}`
                : action.target ?? 'recap'
              : action.target ?? action.id;
      onNavigate?.(target);
      return;
    }
    sendText(action.label).catch(() => {});
  }

  return (
    <ScrollView contentContainerStyle={styles.root} keyboardShouldPersistTaps="handled" testID="travel-concierge-screen">
      {onBack && <KitButton label={ko ? '여행으로 돌아가기' : 'Back to Travel'} run={onBack} variant="secondary" />}

      <Card tone="green">
        <View style={styles.rowBetween}>
          <Text accessibilityRole="header" style={styles.heroTitle}>
            {ko ? '실시간 AI 여행 컨시어지' : 'Real-Time AI Travel Concierge'}
          </Text>
          <Pressable
            accessibilityRole="button"
            accessibilityLabel={ko ? '언어 전환' : 'Switch language'}
            onPress={() => setLang(prev => (prev === 'ko' ? 'en' : 'ko'))}
            style={styles.langPill}
          >
            <Text style={styles.langText}>{ko ? 'EN' : '한국어'}</Text>
          </Pressable>
        </View>
        <Text style={styles.heroSub}>
          {ko
            ? '결제, 키오스크, 즉시 Tax-Free, 하드웨어 지갑 잠금, 예약 문제와 응급 상황까지 한국어·영어로 즉시 해결해 드립니다.'
            : 'Instant bilingual help for payments, kiosks, Instant Tax-Free, hardware wallet lock, bookings, and emergencies.'}
        </Text>
      </Card>

      {missingConsent && (
        <Card style={styles.consentBanner} testID="concierge-consent-banner">
          <Text style={type.label}>
            {ko ? 'AI 실시간 상담 동의가 필요합니다' : 'Concierge Consent Required'}
          </Text>
          <Text style={type.small}>
            {ko
              ? '상담 내역 저장 및 운영자 이관을 위해 아래 버튼으로 동의를 완료해 주세요.'
              : 'Grant concierge consent below to chat with AI concierge or escalate to live support.'}
          </Text>
          <KitButton
            label={busy ? (ko ? '동의 처리 중...' : 'Granting Consent...') : ko ? '상담 동의하고 시작하기' : 'Grant Concierge Consent'}
            run={() => {
              grantConciergeConsent().catch(() => {});
            }}
            disabled={busy}
            testID="concierge-grant-consent-btn"
          />
        </Card>
      )}

      {/* Optional attached order / reservation context */}
      {linkedOrder && (
        <View testID="concierge-order-context">
          <Card>
            <View style={styles.rowBetween}>
              <Text style={type.label}>{ko ? '연결된 주문 · 예약 컨텍스트' : 'Linked Order / Booking Context'}</Text>
              <Pressable
                accessibilityRole="button"
                accessibilityLabel={attachOrder ? (ko ? '컨텍스트 첨부 해제' : 'Detach context') : (ko ? '컨텍스트 첨부' : 'Attach context')}
                onPress={() => setAttachOrder(prev => !prev)}
                style={[styles.togglePill, attachOrder && styles.togglePillOn]}
              >
                <Text style={[styles.toggleText, attachOrder && styles.toggleTextOn]}>
                  {attachOrder ? (ko ? '첨부 중' : 'Attached') : (ko ? '제외됨' : 'Detached')}
                </Text>
              </Pressable>
            </View>
            {!!linkedOrder.storeName && <Row label={ko ? '장소 · 매장' : 'Place / Store'} value={linkedOrder.storeName} />}
            {!!linkedOrder.orderRef && <Row label={ko ? '주문 번호' : 'Order Ref'} value={linkedOrder.orderRef} />}
            {!!linkedOrder.bookingRef && <Row label={ko ? '예약 번호' : 'Booking Ref'} value={linkedOrder.bookingRef} />}
            {!!linkedOrder.escrowStage && <Row label={ko ? '진행 상태' : 'Stage'} value={linkedOrder.escrowStage} />}
          </Card>
        </View>
      )}

      {/* Immediate Korea Emergency Hotlines Banner */}
      {showEmergencyBanner && (
        <View style={styles.emergencyCard} testID="concierge-emergency-banner" accessibilityRole="alert">
          <Text style={styles.emergencyTitle}>
            {ko ? '대한민국 긴급 연락처 (24시간 즉시 연결)' : 'Korea Emergency Hotlines (24/7 Immediate Call)'}
          </Text>
          <Text style={styles.emergencySub}>
            {ko
              ? '신변 안전·의료·도난 등 긴급 상황에서는 AI 응답을 기다리지 말고 아래 번호로 바로 전화하세요.'
              : 'For safety, medical, or theft emergencies, call these official Korea numbers immediately.'}
          </Text>
          <View style={styles.hotlineList}>
            {EMERGENCY_HOTLINES.map(item => (
              <Pressable
                key={item.number}
                accessibilityRole="button"
                accessibilityLabel={`${item.number} ${ko ? item.koTitle : item.enTitle}`}
                onPress={() => dialNumber(item.number)}
                style={styles.hotlineRow}
              >
                <View style={styles.hotlineBadge}>
                  <Text style={styles.hotlineNum}>{item.number}</Text>
                </View>
                <View style={styles.hotlineMeta}>
                  <Text style={styles.hotlineTitle}>{ko ? item.koTitle : item.enTitle}</Text>
                  <Text style={styles.hotlineDesc}>{ko ? item.koDesc : item.enDesc}</Text>
                </View>
                <Text style={styles.callCta}>{ko ? '전화' : 'Call'}</Text>
              </Pressable>
            ))}
          </View>
        </View>
      )}

      {/* Quick-Help Topic Chips */}
      <Card>
        <Text style={type.label}>{ko ? '빠른 문제 해결 도우미' : 'Quick Help Topics'}</Text>
        <View style={styles.chipWrap}>
          {QUICK_TOPICS.map(topic => {
            const selected = activeCategory === topic.category;
            return (
              <Pressable
                key={topic.category}
                accessibilityRole="button"
                accessibilityLabel={ko ? topic.koLabel : topic.enLabel}
                accessibilityState={{selected}}
                disabled={busy}
                onPress={() => {
                  sendText(ko ? topic.koPrompt : topic.enPrompt, topic.category).catch(() => {});
                }}
                style={[styles.topicChip, selected && styles.topicChipOn]}
              >
                <Text style={[styles.topicText, selected && styles.topicTextOn]}>
                  {ko ? topic.koLabel : topic.enLabel}
                </Text>
              </Pressable>
            );
          })}
        </View>
      </Card>

      {/* Conversation Feed */}
      <View style={styles.chatBox} testID="concierge-messages">
        {messages.length === 0 ? (
          <Card>
            <Text style={type.body}>
              {ko
                ? '안녕하세요! 한국 여행 중 결제·키오스크·즉시 면세·예약·분실 등 무엇이든 물어보세요.'
                : 'Hello! Ask anything about KRWC payments, kiosks, Instant Tax-Free, bookings, or emergencies in Korea.'}
            </Text>
          </Card>
        ) : (
          messages.map(msg => {
            const isUser = msg.role === 'user';
            return (
              <View
                key={`${msg.seq}-${msg.role}`}
                style={[styles.bubble, isUser ? styles.userBubble : styles.assistantBubble]}
                testID={`concierge-msg-${msg.seq}`}
              >
                <Text style={[styles.roleTag, isUser && styles.userRoleTag]}>
                  {[
                    isUser
                      ? ko
                        ? '나'
                        : 'You'
                      : msg.role === 'operator'
                        ? ko
                          ? '운영자'
                          : 'Operator'
                        : ko
                          ? 'AI 컨시어지'
                          : 'AI Concierge',
                    msg.createdAt ? `${formatKSTTime(msg.createdAt)} KST` : '',
                  ]
                    .filter(Boolean)
                    .join(' · ')}
                </Text>
                <Text style={[styles.bubbleBody, isUser && styles.userBody]}>{msg.body}</Text>
                {!isUser && msg.structuredActions && msg.structuredActions.length > 0 && (
                  <View style={styles.actionRow}>
                    {msg.structuredActions.map(action => (
                      <Pressable
                        key={action.id}
                        accessibilityRole="button"
                        accessibilityLabel={action.label}
                        onPress={() => handleStructuredAction(action)}
                        style={styles.actionPill}
                      >
                        <Text style={styles.actionPillText}>{action.label}</Text>
                      </Pressable>
                    ))}
                  </View>
                )}
              </View>
            );
          })
        )}
      </View>

      {(!!lastPlaybook || !!lastProvider) && (
        <View style={styles.rowBetween}>
          {(() => {
            const badge = formatProviderBadge(lastProvider, ko);
            return badge ? (
              <View testID="concierge-provider-badge">
                <Chip label={badge.label} tone={badge.isAi ? 'ok' : 'off'} />
              </View>
            ) : null;
          })()}
          {!!lastPlaybook && (
            <Chip label={`${ko ? '가이드' : 'Playbook'}: ${lastPlaybook}`} tone={activeSeverity === 'critical' ? 'wait' : 'ok'} />
          )}
          {recommendEscalate && (
            <Chip label={ko ? '운영자 연결 권장' : 'Operator Escalation Recommended'} tone="wait" />
          )}
        </View>
      )}

      {/* Composer */}
      <Card>
        <TextInput
          accessibilityLabel={ko ? 'AI 상담 메시지 입력' : 'Ask AI concierge'}
          placeholder={
            ko
              ? '문제 상황을 입력해 주세요 (예: 결제 오류, 여권 분실, 키오스크 문의)'
              : 'Describe your question (e.g. payment error, lost passport, kiosk help)'
          }
          placeholderTextColor={inputPlaceholder}
          value={draft}
          onChangeText={setDraft}
          multiline
          style={styles.input}
          maxLength={600}
        />
        <View style={styles.buttonStack}>
          <KitButton
            label={busy ? (ko ? '답변 작성 중...' : 'Responding...') : ko ? 'AI에게 질문 보내기' : 'Send to AI Concierge'}
            run={() => {
              sendText(draft).catch(() => {});
            }}
            disabled={busy || !draft.trim()}
          />
          <KitButton
            label={ko ? '운영자 상담 연결' : 'Escalate to Human Operator'}
            detail={
              ko
                ? '현재 대화와 주문 컨텍스트를 실시간 운영 지원 큐로 즉시 전달합니다.'
                : 'Transfers this conversation and order context directly to live operator support.'
            }
            run={() => {
              escalateToOperator().catch(() => {});
            }}
            disabled={busy}
            variant="secondary"
            testID="concierge-escalate-btn"
          />
        </View>
      </Card>

      {/* Escalation Confirmation Card */}
      {escalation && (
        <View testID="concierge-escalation-card">
          <Card>
            <View style={styles.rowBetween}>
              <Text style={type.section}>{ko ? '운영자 상담 티켓 접수됨' : 'Operator Support Ticket Created'}</Text>
              <Chip
                label={dispatchStateLabel(escalation.dispatchState, ko)}
                tone={escalation.dispatchState === 'acked' ? 'ok' : 'wait'}
              />
            </View>
            {!!escalation.ticketId && <Row label={ko ? '티켓 번호' : 'Ticket ID'} value={escalation.ticketId} />}
            <Row label={ko ? '이관 ID' : 'Escalation ID'} value={escalation.escalationId} />
            <Row label={ko ? '분류 · 긴급도' : 'Category / Severity'} value={`${escalation.category} · ${escalation.severity}`} />
            {!!escalation.dispatchError && <Text style={styles.errorText}>{escalation.dispatchError}</Text>}
            {activeSessionId && (
              <KitButton
                label={refreshing ? (ko ? '운영자 답변 확인 중...' : 'Checking Operator Replies...') : ko ? '운영자 답변 새로고침' : 'Refresh Operator Replies'}
                run={() => {
                  refreshSession(activeSessionId).catch(() => {});
                }}
                disabled={busy || refreshing}
                variant="secondary"
                testID="concierge-refresh-btn"
              />
            )}
          </Card>
        </View>
      )}

      {!!errorText && (
        <View style={styles.errorBox} accessibilityRole="alert">
          <Text style={styles.errorText}>{errorText}</Text>
        </View>
      )}
    </ScrollView>
  );
}

const styles = StyleSheet.create({
  root: {gap: space.m, paddingBottom: 28},
  heroTitle: {fontFamily: font, fontSize: 19, fontWeight: '800', color: '#ffffff', flex: 1},
  heroSub: {fontFamily: font, fontSize: 14, lineHeight: 20, color: color.onGreenSoft},
  rowBetween: {flexDirection: 'row', justifyContent: 'space-between', alignItems: 'center', gap: 8, flexWrap: 'wrap'},
  langPill: {backgroundColor: color.mint, borderRadius: radius.pill, paddingHorizontal: 12, paddingVertical: 5},
  langText: {fontFamily: font, fontSize: 12, fontWeight: '800', color: color.deep},
  togglePill: {
    borderRadius: radius.pill,
    borderWidth: 1,
    borderColor: color.line,
    backgroundColor: color.ground,
    paddingHorizontal: 10,
    paddingVertical: 4,
  },
  togglePillOn: {backgroundColor: color.mint, borderColor: color.green},
  toggleText: {fontFamily: font, fontSize: 12, fontWeight: '700', color: color.mute},
  toggleTextOn: {color: color.deep},
  emergencyCard: {
    backgroundColor: color.dangerBg,
    borderRadius: radius.l,
    borderWidth: 1.5,
    borderColor: color.danger,
    padding: space.l,
    gap: space.s,
  },
  emergencyTitle: {fontFamily: font, fontSize: 16, fontWeight: '800', color: color.danger},
  emergencySub: {fontFamily: font, fontSize: 13, lineHeight: 19, color: color.ink},
  hotlineList: {gap: 8, marginTop: 4},
  hotlineRow: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 10,
    backgroundColor: color.sheet,
    borderRadius: radius.m,
    padding: 10,
    borderWidth: 1,
    borderColor: color.danger,
  },
  hotlineBadge: {
    backgroundColor: color.danger,
    borderRadius: radius.s,
    paddingHorizontal: 10,
    paddingVertical: 6,
    minWidth: 58,
    alignItems: 'center',
  },
  hotlineNum: {fontFamily: font, fontSize: 15, fontWeight: '800', color: '#ffffff'},
  hotlineMeta: {flex: 1, gap: 2},
  hotlineTitle: {fontFamily: font, fontSize: 14, fontWeight: '800', color: color.ink},
  hotlineDesc: {fontFamily: font, fontSize: 12, color: color.mute},
  callCta: {fontFamily: font, fontSize: 13, fontWeight: '800', color: color.danger},
  chipWrap: {flexDirection: 'row', flexWrap: 'wrap', gap: 8},
  topicChip: {
    paddingHorizontal: 12,
    paddingVertical: 8,
    borderRadius: radius.pill,
    borderWidth: 1,
    borderColor: color.line,
    backgroundColor: color.ground,
  },
  topicChipOn: {backgroundColor: color.green, borderColor: color.green},
  topicText: {fontFamily: font, fontSize: 13, fontWeight: '700', color: color.ink},
  topicTextOn: {color: '#ffffff'},
  chatBox: {gap: 10},
  bubble: {borderRadius: radius.l, padding: space.m, gap: 6, borderWidth: 1},
  userBubble: {backgroundColor: color.green, borderColor: color.green, alignSelf: 'flex-end', maxWidth: '90%'},
  assistantBubble: {backgroundColor: color.sheet, borderColor: color.line, alignSelf: 'flex-start', maxWidth: '94%'},
  roleTag: {fontFamily: font, fontSize: 11, fontWeight: '800', color: color.mute},
  userRoleTag: {color: color.mint},
  bubbleBody: {fontFamily: font, fontSize: 15, lineHeight: 22, color: color.ink},
  userBody: {color: '#ffffff'},
  actionRow: {flexDirection: 'row', flexWrap: 'wrap', gap: 6, marginTop: 4},
  actionPill: {
    backgroundColor: color.mintSoft,
    borderRadius: radius.pill,
    paddingHorizontal: 10,
    paddingVertical: 6,
    borderWidth: 1,
    borderColor: color.green,
  },
  actionPillText: {fontFamily: font, fontSize: 12, fontWeight: '700', color: color.deep},
  input: {
    fontFamily: font,
    fontSize: 15,
    borderWidth: 1,
    borderColor: '#8fa497',
    borderRadius: radius.m,
    padding: 12,
    minHeight: 72,
    textAlignVertical: 'top',
    color: color.ink,
    backgroundColor: color.sheet,
  },
  buttonStack: {gap: 8, marginTop: 6},
  errorBox: {backgroundColor: color.dangerBg, borderRadius: radius.m, padding: 12},
  errorText: {fontFamily: font, fontSize: 14, color: color.danger},
  consentBanner: {backgroundColor: color.amberBg, borderColor: color.amber},
});
