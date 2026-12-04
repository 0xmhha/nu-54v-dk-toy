import {TextInput} from 'react-native';
import Renderer from 'react-test-renderer';
import {TravelHome} from '../src/travel/TravelHome.tsx';

const mockBranch = 'd6d10219-1c27-492c-9bdf-ec14d7d092bd';
const mockAsset = '0x' + 'a'.repeat(40);
const mockOther = 'd58a59db-25fe-4d17-a2a0-d50f28362399';
const mockID = '92902f3f-51a6-4358-96b5-7f49478d86ae';
const mockJournal = new Map<string,string>();
type Operation = {operation:string; branch:string; slot:string; requestKey:string; partySize:number;
  termsVersion:number; asset:string; deposit:string; balance:string};
const mockCalls: Operation[] = [];
let mockSubject = mockBranch;
let mockActiveBranch = mockBranch;
let mockOutcome: 'sold_out'|'terms_changed'|'lost'|'accepted' = 'accepted';
let mockBookingsState = 'reserved';
let mockCancelled = false;
const futureStart = () => new Date(Date.now() + 86_400_000).toISOString();
let mockExpiresAt = futureStart();
let mockCurrentOptions = false;
let mockRandomCounter = 0;
jest.mock('../src/travel/publicDeployment.ts', () => ({approvedTravelOrigin: 'https://places.example'}));

jest.mock('../src/specs/NativeRenterBle.ts', () => ({
  __esModule: true,
  default: {loadDevices: async () => ''},
}));

jest.mock('../src/specs/NativeCommerceHttp.ts', () => ({
  __esModule: true,
  default: {
    loadJournal: async (name:string) => mockJournal.get(name) ?? '',
    saveJournal: async (name:string,value:string) => {mockJournal.set(name,value);},
    loadProfile: async () => {
      return JSON.stringify({
      scope: {role: 'customer', branchRef: mockActiveBranch, subjectRef: mockSubject, tenantRef: mockBranch,
        expiresAt: Math.floor(Date.now() / 1000) + 120},
      pin: 'a'.repeat(64),
      payment: {chain: 8283, contract: '0x' + 'b'.repeat(40), beneficiary: '0x' + 'c'.repeat(40),
        signer: '0x' + 'd'.repeat(40), asset: mockAsset, merchantId: 'e'.repeat(64), keyVersion: 1,
        beneficiaryVersion: 1, maxBaseUnits: '30000000'},
    });},
    randomBytes: async () => (++mockRandomCounter===1 ? 'AAAAAAAAAAAAAAAAAAAAAA==' : 'AQAAAAAAAAAAAAAAAAAAAA=='),
    exchange: async (_slot: string, command: string) => {
      const {travel} = JSON.parse(command) as {travel:Operation};
      mockCalls.push(travel);
      if (travel.operation==='hold' || travel.operation==='reserve') {
        expect([...mockJournal.values()].some(value=>value.includes(travel.requestKey))).toBe(true);
        if (mockOutcome==='lost') throw new Error('native timeout');
        if (mockOutcome!=='accepted') return JSON.stringify({error:mockOutcome});
        return JSON.stringify({booking:{id:mockID, state:travel.operation==='reserve'?'reserved':'held', cancellation:'새 취소 조건',
          expiresAt:futureStart(), ...travel}});
      }
      if (travel.operation==='cancel') {mockCancelled=true; return JSON.stringify({bookingRef:mockID});}
      if (travel.operation==='my-bookings') return JSON.stringify({bookings:[{id:mockID, state:mockCancelled?'cancelled':mockBookingsState, partySize:1,
        termsVersion:1, expiresAt:mockExpiresAt, cancellation:'이전 취소 조건', asset:mockAsset, deposit:'10000000', balance:'20000000'}]});
      if (travel.operation==='cancel-preview') return JSON.stringify({cancellationPreview:{canCancel:true,
        cancellationDeadline:new Date(Date.now()+60_000).toISOString(), legs:[]}});
      if (travel.operation==='legs') return '{"legs":[]}';
      if (travel.operation!=='options') throw new Error(travel.operation);
      return JSON.stringify({slots: [{id:mockCurrentOptions ? mockOther : mockBranch,
        termsVersion:mockCurrentOptions ? 2 : 1, remaining:3,
        startsAt:mockCurrentOptions ? '2026-12-01T13:00:00Z' : '2026-12-01T12:00:00Z',
        cancellation:mockCurrentOptions ? '새 취소 조건' : '이전 취소 조건',
        asset:mockAsset, deposit:mockCurrentOptions ? '12000000' : '10000000', balance:'20000000', payNow:true,
      }]});
    },
  },
}));

let app: Renderer.ReactTestRenderer | undefined;
let source: jest.SpyInstance;

beforeEach(() => {
  mockCalls.length=0;
  mockCancelled=false;
  mockExpiresAt=futureStart();
  mockJournal.clear();
  mockSubject=mockBranch;
  mockActiveBranch=mockBranch;
  mockCurrentOptions=false;
  mockRandomCounter=0;
  const place={region:'seoul',address:'서울',source:'시험 자료',updatedAt:'2026-11-20T00:00:00Z',
    branchRef:mockBranch,capabilities:['booking']};
  source=jest.spyOn(globalThis,'fetch').mockImplementation(async input => {
    const url=String(input);
    return {ok:true,url,json:async()=>url.endsWith('/v1/region-options') ?
      [{code:'seoul',name:'서울'}] : {environment:'synthetic',places:[
        {...place,id:'dining',name:'한식당'},{...place,id:'annex',name:'별관'},
        {...place,id:'other-branch',name:'다른 지점',branchRef:mockOther},
      ]}} as Response;
  });
});

afterEach(async () => {
  source.mockRestore();
  if(app) await Renderer.act(async()=>{app!.unmount();app=undefined;});
});

function button(label: string) {
  return app!.root.findAll(node=>node.props.accessibilityLabel===label && typeof node.props.onPress==='function')[0];
}

async function press(label: string) {
  const target=button(label);
  expect(target).toBeDefined();
  expect(target.props.disabled).toBeFalsy();
  await Renderer.act(async()=>{target.props.onPress();});
}

async function openPlace(name='한식당') {
  await Renderer.act(async()=>{app=Renderer.create(<TravelHome back={()=>{}} permission={async()=>false}/>);});
  await press('서울');
  await press(name);
  await press('예약 가능한 시간');
}

async function chooseTwo() {
  await Renderer.act(async()=>{
    app!.root.findAllByType(TextInput).find(input=>input.props.accessibilityLabel==='인원')!.props.onChangeText('2');
  });
}
const commands=()=>mockCalls.filter(call=>call.operation==='hold' || call.operation==='reserve');
const contents=()=>JSON.stringify(app!.toJSON());

test('an enrolled customer sees both booking actions and the on-site total', async () => {
  await openPlace();
  await chooseTwo();
  expect(button('지금 결제')).toBeDefined();
  expect(button('현장에서 결제')).toBeDefined();
  expect(contents()).toContain('현장에서 결제하면 총 60.00 TestUSDC');
});

test('pay on site sends reserve with the hold fields and shows no payment action', async () => {
  await openPlace();
  await chooseTwo();
  await press('현장에서 결제');
  expect(commands()).toHaveLength(1);
  expect(commands()[0]).toMatchObject({operation:'reserve', branch:mockBranch, slot:mockBranch, partySize:2,
    termsVersion:1, asset:mockAsset, deposit:'20000000', balance:'40000000'});
  expect(commands()[0].requestKey).toMatch(/^[a-f0-9-]{36}$/);
  expect(mockCalls.some(call=>call.operation==='legs' || call.operation==='hold')).toBe(false);
  expect(contents()).toContain('예약 확정 · 현장 결제');
  expect(contents()).toContain('현장에서 결제할 금액 60.00 TestUSDC');
  expect(button('예약 취소 검토')).toBeDefined();
  expect(button('예약금 결제 검토')).toBeUndefined();
  expect(button('잔금 결제 검토')).toBeUndefined();
  expect(button('예약 지급 및 영수증 조회')).toBeUndefined();
  expect([...mockJournal.values()]).toEqual(['']);
});

test('pay now still sends hold', async () => {
  await openPlace();
  await press('지금 결제');
  expect(commands().map(call=>call.operation)).toEqual(['hold']);
});

test('a lost reserve reply is retried with the same request key and mode, after a restart', async () => {
  mockOutcome='lost';
  await openPlace();
  await chooseTwo();
  await press('현장에서 결제');
  const original=commands()[0];
  expect(original.operation).toBe('reserve');
  expect(JSON.parse([...mockJournal.values()][0]).mode).toBe('reserve');
  await Renderer.act(async()=>{app!.unmount();app=undefined;});
  await openPlace();
  expect(button('지금 결제')).toBeUndefined();
  expect(button('현장에서 결제')).toBeUndefined();
  mockOutcome='accepted';
  await press('같은 예약 요청 다시 시도');
  expect(commands()).toEqual([original,original]);
  expect(mockRandomCounter).toBe(1);
  expect(contents()).toContain('예약 확정 · 현장 결제');
});

test('a checkpoint saved before modes existed is retried as hold', async () => {
  mockOutcome='lost';
  await openPlace();
  await press('지금 결제');
  const [name,raw]=[...mockJournal.entries()][0];
  const old=JSON.parse(raw); delete old.mode;
  mockJournal.set(name,JSON.stringify(old));
  await Renderer.act(async()=>{app!.unmount();app=undefined;});
  await openPlace();
  mockOutcome='accepted';
  await press('같은 예약 요청 다시 시도');
  expect(commands().map(call=>call.operation)).toEqual(['hold','hold']);
});

test('my bookings labels a reserved booking and cancel goes through the preview', async () => {
  await openPlace();
  await press('내 예약 다시 열기');
  expect(contents()).toContain('예약 확정 · 현장 결제');
  expect(button('예약금 결제 검토')).toBeUndefined();
  await press('예약 취소 검토');
  expect(mockCalls.some(call=>call.operation==='cancel-preview')).toBe(true);
  expect(contents()).toContain('환불액이 없습니다');
  expect(button('예약 취소 요청 확인')).toBeDefined();
});

test('cancelling a reserved booking sends no legs lookup and shows it cancelled', async () => {
  await openPlace();
  await press('내 예약 다시 열기');
  await press('예약 취소 검토');
  await press('예약 취소 요청 확인');
  const operations=mockCalls.map(call=>call.operation);
  expect(operations).toContain('cancel');
  expect(operations).not.toContain('legs');
  expect(contents()).toContain('취소 완료');
  expect(button('예약 취소 검토')).toBeUndefined();
});

test('a reserved booking past its start has no cancel action and says so', async () => {
  mockExpiresAt=new Date(Date.now()-60_000).toISOString();
  await openPlace();
  await press('내 예약 다시 열기');
  expect(contents()).toContain('예약 확정 · 현장 결제');
  expect(contents()).toContain('이용 시각이 지났습니다 · 현장 결제');
  expect(button('예약 취소 검토')).toBeUndefined();
});
