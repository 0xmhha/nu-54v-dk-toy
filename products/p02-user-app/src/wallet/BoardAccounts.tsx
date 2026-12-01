import React, {useEffect, useState} from 'react';
import {Image, StyleSheet, Text, View} from 'react-native';
import {Card, KitButton, Row} from '../ui/kit.tsx';
import {AccountAssets} from './SeedAccountAssets.tsx';
import {color, font, type} from '../ui/theme.ts';
import {Chooser, Notice, type BoardLifeProps} from './BoardLife.tsx';
import {boardFailure} from './boardReturn.ts';
import type {SeedChainCode, SeedEntry} from './ownerWire.ts';
import {testedBoard} from './profile.ts';
import {receiveQr} from './receivePresentation.ts';
import {boardSignsFrom, seedAccountsPerChain, seedPathText, type SeedChainState, type VerifiedSeedAccount} from './seedAccounts.ts';

// 체인과 계정: the accounts of the BIP-39 seed the board made (spending-wallet.md, "보드 seed와 체인별 계정"). The words
// and the seed stay in the board; the phone picks the chains and asks for more accounts. An address is shown only
// after this phone checked the board's proof of it (seedAccounts.ts verifySeedProof), and for ten minutes after that,
// as on the deposit page.

/** How long a proven address stays on screen. */
const seenFor = 600_000;
const addNote = '보드에서 SW1을 짧게 누르면 계정을 엽니다. PIN은 묻지 않습니다. 거절하려면 SW2를 누르세요.';

export function seedFailure(error: unknown): string {
  const reason = error instanceof Error ? error.message : '';
  const unknownReply = '보드의 답이 이 앱이 아는 형식과 다릅니다. 주소를 보여 주지 않았습니다. 앱과 보드 펌웨어가 최신인지 확인하세요.';
  return ({
    BOARD_NO_SEED: '이 보드는 체인별 계정을 지원하지 않습니다. 보드 펌웨어가 이전 버전이거나 이전 펌웨어로 등록한 보드입니다. 받기, 결제, 반납은 그대로 쓸 수 있습니다.',
    SEED_ADDRESS: '보드가 보낸 주소가 공개키로 계산한 주소와 다릅니다. 이 보드의 어떤 주소로도 보내지 마세요.',
    SEED_ACCOUNT_SIGNATURE: '계정 키의 서명을 확인하지 못했습니다. 이 주소로 보내지 마세요.',
    SEED_BOARD_SIGNATURE: '이 휴대전화에 등록된 보드가 서명하지 않았습니다. 이 주소로 보내지 마세요.',
    SEED_CHAINS: unknownReply, SEED_CHAIN_TABLE: unknownReply, SEED_ACCOUNTS: unknownReply, SEED_ENTRY: unknownReply,
    SEED_PROOF: unknownReply, SEED_ADD_REPLY: unknownReply,
  } as Record<string, string>)[reason] ?? boardFailure(error);
}

/** What one chain asks the owner to know before sending anything to its accounts. */
function chainNotes(chain: SeedChainState) {
  const notes: string[] = [];
  if (chain.code === 1) notes.push('0번은 결제와 반납에 쓰는 보드 계정이고 받기 화면의 주소와 같습니다.');
  if (chain.code === 2) notes.push('Ethereum Sepolia의 계정은 같은 번호의 StableNet 계정과 주소가 같습니다. 두 체인은 서명에 들어가는 체인 ID로 구분합니다.');
  if (chain.code === 3) notes.push('tb1로 시작하는 주소는 Bitcoin 시험 네트워크 모두에서 같습니다. 이 앱은 Signet만 읽습니다.');
  return notes;
}

/** An account the board does not sign from (seedAccounts.ts boardSignsFrom): proven, but not offered for deposits. */
const notYetNote = '보드가 아직 이 계정에서 보내지 못합니다. 보낸 돈을 되찾을 수 없으니 이 주소로 보내지 마세요.';

export function AccountsPage(props: BoardLifeProps) {
  const board = testedBoard(props.stored);
  const [wallet, setWallet] = useState<{chains: SeedChainState[]; entries: SeedEntry[]}>();
  const [noSeed, setNoSeed] = useState(false);
  const [chosen, setChosen] = useState<SeedChainCode>();
  const [proven, setProven] = useState<Record<string, VerifiedSeedAccount & {at: number}>>({});
  const [clock, setClock] = useState(Date.now());
  useEffect(() => {
    const timer = setInterval(() => setClock(Date.now()), 5000);
    return () => clearInterval(timer);
  }, []);
  if (!board) return <Notice title="아직 쓸 수 없습니다" body="이 등록에서 서명 시험을 통과해야 보드의 계정을 보여 줍니다.">
    <KitButton label="설정 이어서 하기" run={() => props.go('setup')} variant="secondary" /></Notice>;
  const generation = BigInt(board.generation);
  const fail = (error: unknown) => {
    if (error instanceof Error && error.message === 'BOARD_NO_SEED') setNoSeed(true);
    return seedFailure(error);
  };
  const keep = (accounts: VerifiedSeedAccount[]) => {
    const at = Date.now();
    setClock(at);
    setProven(before => ({...before, ...Object.fromEntries(accounts.map(account => [`${account.code}/${account.index}`, {...account, at}]))}));
  };
  const read = (handle: string) => props.work(async () => {
    const next = await props.withBoard(handle, session => session.seedWallet(generation));
    setNoSeed(false);
    setWallet(next);
    props.say('');
  }, fail);

  const intro = <Text style={type.body}>보드가 직접 만든 시드 하나에서 체인마다 계정을 만듭니다. 복구 단어와 시드는 보드 밖으로 나오지 않고 이 휴대전화에도 없습니다. 체인마다 0번부터 차례로 8개까지 열 수 있습니다.</Text>;
  if (noSeed) return <>{intro}
    <Notice tone="stop" title="이 보드는 체인별 계정을 지원하지 않습니다" body={seedFailure(new Error('BOARD_NO_SEED'))} />
    <Chooser props={props} label="보드 연결해 다시 확인" run={read} /></>;
  if (!wallet) return <>{intro}<Chooser props={props} label="보드 연결해 체인 읽기" run={read} /></>;

  const chain = chosen && wallet.chains.find(item => item.code === chosen);
  if (!chain) return <>{intro}
    {wallet.chains.map(item => <KitButton key={item.code} variant="row" label={item.label}
      detail={item.active ? `계정 ${item.active}개 · ${item.coinName}` : '사용 안 함'} run={() => setChosen(item.code)} disabled={props.busy} />)}
    <Chooser props={props} label="보드 연결해 다시 읽기" run={read} /></>;

  const accounts = Array.from({length: chain.active}, (_, index) => {
    const shown = proven[`${chain.code}/${index}`];
    return {index, shown: shown && Math.max(clock, shown.at) - shown.at < seenFor ? shown : undefined};
  });
  const prove = (handle: string) => props.work(async () => {
    keep(await props.withBoard(handle, async session => {
      const done: VerifiedSeedAccount[] = [];
      for (const {index} of accounts) done.push(await session.proveSeedAccount(chain.code, index));
      return done;
    }));
    props.say('보드의 서명과 주소를 이 휴대전화에서 확인했습니다.');
  }, fail);
  const next = chain.active;
  const add = (handle: string) => props.work(async () => {
    const added = await props.withBoard(handle, session => session.addSeedAccount(generation, chain.code, next,
      () => props.wait({flow: 'account', step: 'approve', note: addNote})));
    keep([added]);
    setWallet(before => before && {
      chains: before.chains.map(item => item.code === chain.code ? {...item, active: Math.max(item.active, next + 1)} : item),
      entries: before.entries,
    });
    props.say(`${chain.label} ${next}번 계정을 열었습니다.`);
  }, fail);

  return <>
    <Card><Row label="네트워크" value={chain.label} /><Row label="코인" value={chain.coinName} /><Row label="열린 계정" value={`${chain.active}개 / ${seedAccountsPerChain}개`} /></Card>
    {chainNotes(chain).map(note => <Notice key={note} body={note} />)}
    {accounts.map(({index, shown}) => <Card key={index}>
      <Row label={`${index}번 계정`} value={seedPathText(chain.code, index)} />
      {!shown ? <Text style={type.small}>주소를 확인하지 않았습니다. 보드를 연결해 확인하면 10분 동안 보여 줍니다.</Text>
        : boardSignsFrom(chain.code, index) ? <View style={styles.account}>
          <View style={styles.qr}><Image accessibilityLabel={`${chain.label} ${index}번 계정 주소 QR`} source={{uri: receiveQr(shown.address)}} style={styles.qrImage} /></View>
          <Text selectable style={styles.address}>{shown.address}</Text>
          <KitButton label={`${index}번 주소 공유`} run={() => props.copy(shown.address)} variant="secondary" disabled={props.busy} />
        </View> : <View style={styles.account} testID={`seed-account-not-yet-${chain.code}-${index}`}>
          <Text style={styles.risk}>아직 입금할 수 없습니다</Text>
          <Text style={type.small}>{notYetNote}</Text>
          <Text selectable={false} style={styles.address}>{shown.address}</Text>
        </View>}
      {shown && <AccountAssets props={props} account={shown} />}
    </Card>)}
    {accounts.some(account => !account.shown) && <Chooser props={props} label="보드 연결해 주소 확인" run={prove} />}
    {next < seedAccountsPerChain
      ? <><Text style={type.body}>{next ? `다음은 ${next}번 계정(${seedPathText(chain.code, next)})입니다.` : '이 체인은 아직 쓰지 않습니다. 0번 계정을 열면 씁니다.'} 보드에서 SW1을 누르면 열리고 PIN은 묻지 않습니다.</Text>
        <Chooser props={props} label={next ? `보드에서 ${next}번 계정 열기` : '보드에서 이 체인 켜기'} run={add} /></>
      : <Notice body="이 체인의 계정 8개를 모두 열었습니다." />}
    <KitButton label="체인 목록" run={() => setChosen(undefined)} variant="secondary" disabled={props.busy} />
  </>;
}

const styles = StyleSheet.create({
  account: {gap: 10},
  risk: {fontFamily: font, fontSize: 15, lineHeight: 22, fontWeight: '700', color: color.danger},
  address: {fontFamily: 'monospace', fontSize: 14, lineHeight: 20, color: color.ink, backgroundColor: color.sheet, borderRadius: 8, padding: 10},
  qr: {alignItems: 'center'}, qrImage: {width: 240, height: 240},
});
