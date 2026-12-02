import React, {useState} from 'react';
import {StyleSheet, Text, View} from 'react-native';
import {stableNetCoin} from '@nu54/protocol';
import {KitButton, Row} from '../ui/kit.tsx';
import {color, font, type} from '../ui/theme.ts';
import {
  historyChains, historyReadRpc, isZeroAddress, maxTokens, readAccountBalances, readSignetAccount, readTransferPage, shortAddress, transferTime,
  type AccountBalances, type AssetToken, type Transfer, type TransferPage,
} from './accountAssets.ts';
import {credential, Notice, type BoardLifeProps} from './BoardLife.tsx';
import {networkRows, serverFor} from './networks.ts';
import {formatReadAmount} from './readProfiles.ts';
import {boardSignsFrom, type VerifiedSeedAccount} from './seedAccounts.ts';
import {publicSignetIndexer} from './signetIndexer.ts';
import {amountText, storeToken, tokensOf, type ListedToken} from './tokens.ts';

// 체인과 계정 → one proven account: its balances and its on-chain transfers, read from the chain node of the network
// settings when the owner asks (accountAssets.ts; board-account-assets.md). Nothing is read before the button is pressed,
// and nothing read is stored. The address itself stays where BoardAccounts shows it; this section never repeats it.

export function assetFailure(error: unknown): string {
  const reason = error instanceof Error ? error.message : '';
  if (reason === 'NO_NATIVE') return '이 앱에서는 체인을 읽을 수 없습니다.';
  if (reason === 'NETWORK_OFF') return '네트워크 설정에서 꺼 둔 네트워크입니다. 켜면 읽습니다.';
  if (reason === 'BTC_SERVER') return 'Bitcoin은 공개 Signet 조회 서비스로만 읽습니다. 네트워크 설정에서 직접 지정한 서버를 지우면 읽습니다.';
  if (/^(EVM_RPC_CHAIN|WALLET_READ_CHAIN)$/.test(reason)) return '서버가 다른 네트워크라고 답했습니다. 네트워크 설정의 서버를 확인하세요.';
  if (reason === 'EVM_LOGS_REORG') return '읽는 동안 블록이 바뀌었습니다. 다시 읽으세요.';
  if (/^EVM_LOGS_(REFUSED|SIZE)$/.test(reason)) return '서버가 전송 기록 조회를 받아 주지 않았습니다. 잠시 뒤 다시 읽거나 네트워크 설정에서 다른 서버를 쓰세요.';
  if (/^EVM_LOGS_(SCHEMA|SCOPE)$/.test(reason) || /^EVM_(BLOCK|BALANCE_SCHEMA|RPC_SHAPE|RPC_QUANTITY)$/.test(reason) || /^BTC_INDEX_/.test(reason))
    return '서버의 답이 맞지 않아 보여 주지 않았습니다. 네트워크 설정의 서버를 확인하세요.';
  return '서버에서 읽지 못했습니다. 인터넷 연결과 네트워크 설정의 서버를 확인하세요.';
}

type EvmRead = {kind: 'evm'; server: string; tokens: AssetToken[]; balances?: AccountBalances; balanceError?: string; page?: TransferPage; historyError?: string};
type BtcRead = {kind: 'btc'; amount?: string; point?: string; balanceError?: string};

/** The tokens the operator's signed list names for the network of seed chain `code`: each network takes its own row. */
export const operatorListed = (code: 1 | 2, props: Pick<BoardLifeProps, 'listed' | 'listedSepolia'>): ListedToken[] =>
  (code === 1 ? props.listed : props.listedSepolia) ?? [];

/** The tokens one account is read for: the coin first, then the store's token and the listed and added ones. */
async function accountTokens(props: BoardLifeProps, code: 1 | 2) {
  const policy = await credential().then(value => value.policy, () => undefined);
  const id = code === 1 ? 'stable' : 'eth';
  const row = networkRows(props.stored.walletRead, {store: policy?.rpc}).find(item => item.key === id)!;
  const listed = tokensOf(row, props.stored.verified, props.stored.walletRead, code === 1 && policy ? [storeToken(policy)] : [], operatorListed(code, props));
  const tokens: AssetToken[] = [{symbol: historyChains[code].coin.symbol, decimals: historyChains[code].coin.decimals}];
  // StableNet's coin is also listed as the token at 0x…1000: one balance, shown once as the coin.
  for (const token of listed) if (token.contract && token.contract !== stableNetCoin.asset) tokens.push({contract: token.contract, symbol: token.symbol, decimals: token.decimals});
  return {row, tokens: tokens.slice(0, maxTokens)};
}

const money = (units: bigint, token: AssetToken) => `${amountText(units.toString(), token.decimals)} ${token.symbol}`;

function TransferLine({row}: {row: Transfer}) {
  const sign = row.direction === 'in' ? '+' : row.direction === 'out' ? '−' : '';
  const head = {in: '들어옴', out: '나감', self: '자기 계정으로'}[row.direction];
  const other = isZeroAddress(row.counterparty) ? (row.direction === 'in' ? '새로 발행' : '소각')
    : row.direction === 'self' ? '같은 계정' : `${shortAddress(row.counterparty)}${row.direction === 'in' ? '에서' : '으로'}`;
  const state = row.final ? '확정' : `확정 전 · ${row.confirmations}블록 확인`;
  return <View style={styles.line} accessible accessibilityLabel={`${head} ${money(row.amount, row.token)}, ${other}, 블록 ${row.block}, ${state}`}>
    <Text style={[styles.amount, !row.final && styles.pending]}>{`${head} ${sign}${money(row.amount, row.token)}`}</Text>
    <Text style={type.small}>{[other, `블록 #${row.block}`, row.time === undefined ? undefined : transferTime(row.time), state].filter(Boolean).join(' · ')}</Text>
  </View>;
}

export function AccountAssets({props, account}: {props: BoardLifeProps; account: VerifiedSeedAccount}) {
  const [read, setRead] = useState<EvmRead | BtcRead>();
  const [reading, setReading] = useState(false);
  const signs = boardSignsFrom(account.code, account.index);
  const exchange = () => {
    const native = props.native;
    if (!native) throw new Error('NO_NATIVE');
    return (url: string, packet: string) => native.evmRpc(url, packet);
  };

  const readEvm = async (code: 1 | 2, more?: EvmRead) => {
    const chain = historyChains[code];
    let next: EvmRead;
    if (more) next = {...more, historyError: undefined};
    else {
      const {row, tokens} = await accountTokens(props, code);
      if (row.hidden) throw new Error('NETWORK_OFF');
      next = {kind: 'evm', server: row.server, tokens};
    }
    const {tokens} = next;
    const rpc = historyReadRpc(next.server, exchange());
    if (!more) {
      try { next.balances = await readAccountBalances(rpc, chain, account.address, tokens); } catch (error) { next.balanceError = assetFailure(error); }
    }
    try {
      const page = await readTransferPage(rpc, chain, account.address, tokens, more?.page ? {before: more.page.from, span: more.page.span} : {});
      next.page = more?.page ? {...page, rows: [...more.page.rows, ...page.rows], to: more.page.to} : page;
    } catch (error) {
      next.historyError = assetFailure(error);
    }
    return next;
  };
  const readBtc = async (): Promise<BtcRead> => {
    if (props.stored.walletRead?.disabled?.includes('btc')) throw new Error('NETWORK_OFF');
    if (serverFor('btc', props.stored.walletRead).server !== publicSignetIndexer) throw new Error('BTC_SERVER');
    const result = await readSignetAccount(exchange(), account);
    return {kind: 'btc', amount: result.amount, point: result.point};
  };
  const run = (more?: EvmRead) => {
    setReading(true);
    (account.code === 3 ? readBtc() : readEvm(account.code, more))
      .catch((error): EvmRead | BtcRead => account.code === 3 ? {kind: 'btc', balanceError: assetFailure(error)}
        : {kind: 'evm', server: more?.server ?? '', tokens: more?.tokens ?? [], balanceError: assetFailure(error), historyError: assetFailure(error)})
      .then(value => { setRead(value); setReading(false); });
  };
  const disabled = props.busy || reading;
  const privacy = <Text style={type.small}>이 계정의 주소를 네트워크 설정의 서버에 보내 잔액과 기록을 읽습니다. 읽은 것은 이 화면을 닫으면 지웁니다.</Text>;

  if (!read) return <View style={styles.box}>{privacy}
    <KitButton label={reading ? '읽는 중' : `${account.index}번 잔액과 전송 기록 읽기`} run={() => run()} variant="secondary" disabled={disabled} /></View>;

  if (read.kind === 'btc') return <View style={styles.box}>
    <Text accessibilityRole="header" style={type.label}>잔액</Text>
    {read.balanceError ? <Notice tone="stop" body={read.balanceError} />
      : <><Row label="Signet BTC" value={formatReadAmount(read.amount!, 8)} /><Text style={type.small}>다섯 블록 넘게 확인된 것만 셉니다. {read.point}</Text></>}
    {!signs && !!read.amount && read.amount !== '0' && <Notice tone="stop" title="이 계정에 돈이 있습니다" body="보드가 아직 이 계정에서 보내지 못합니다. 이 계정의 돈을 꺼내는 방법은 아직 없으니 더 보내지 마세요." />}
    <Notice body="Bitcoin 계정의 전송 기록은 아직 보여 주지 않습니다." />
    <KitButton label={reading ? '읽는 중' : '다시 읽기'} run={() => run()} variant="secondary" disabled={disabled} />
  </View>;

  const chain = historyChains[account.code as 1 | 2];
  const held = read.balances?.rows.some(row => row.finalized !== 0n || row.latest !== 0n);
  return <View style={styles.box}>
    <Text accessibilityRole="header" style={type.label}>잔액</Text>
    {read.balanceError ? <Notice tone="stop" body={read.balanceError} /> : read.balances && <>
      {read.balances.rows.map(row => <Row key={row.token.contract ?? 'coin'} label={row.token.symbol}
        value={row.latest === row.finalized ? amountText(row.finalized.toString(), row.token.decimals)
          : `${amountText(row.finalized.toString(), row.token.decimals)} (확정) · 최신 ${amountText(row.latest.toString(), row.token.decimals)}`} />)}
      <Text style={type.small}>{`확정 블록 #${read.balances.finalized.number} 기준입니다.`}</Text>
    </>}
    {!signs && held && <Notice tone="stop" title="이 계정에 돈이 있습니다" body="보드가 아직 이 계정에서 보내지 못합니다. 이 계정의 돈을 꺼내는 방법은 아직 없으니 더 보내지 마세요." />}
    <Text accessibilityRole="header" style={type.label}>전송 기록</Text>
    <Text style={type.small}>{chain.coinLog
      ? 'KRWC는 StableNet의 기본 코인입니다. 수수료로 나간 KRWC는 기록에 나오지 않아 잔액과 기록의 합이 다를 수 있습니다.'
      : `${chain.label}의 ${chain.coin.symbol} 송금은 체인에 기록이 남지 않아 여기에 나오지 않습니다. 토큰 송금만 보여 줍니다.`}</Text>
    {read.historyError ? <Notice tone="stop" body={read.historyError} /> : read.page && <>
      {read.page.rows.length ? read.page.rows.map(row => <TransferLine key={`${row.tx}/${row.logIndex}`} row={row} />)
        : <Text style={type.body}>{read.tokens.some(token => token.contract) || chain.coinLog ? '이 범위에 들어오고 나간 기록이 없습니다.' : '이 네트워크에 등록한 토큰이 없어 읽을 기록이 없습니다.'}</Text>}
      <Text style={type.small}>{`블록 #${read.page.from}부터 #${read.page.to}까지 읽었습니다.${read.page.done ? ' 첫 블록까지 모두 읽었습니다.' : ''}`}</Text>
    </>}
    {read.page && !read.page.done && !read.historyError &&
      <KitButton label={reading ? '읽는 중' : '이전 기록 더 읽기'} run={() => run(read)} variant="secondary" disabled={disabled} />}
    <KitButton label={reading ? '읽는 중' : '다시 읽기'} run={() => run()} variant="secondary" disabled={disabled} />
  </View>;
}

const styles = StyleSheet.create({
  box: {gap: 10, paddingTop: 4},
  line: {gap: 2, paddingVertical: 6, borderTopWidth: StyleSheet.hairlineWidth, borderTopColor: color.line},
  amount: {fontFamily: font, fontSize: 15, lineHeight: 22, fontWeight: '700', color: color.ink},
  pending: {color: color.amber},
});
