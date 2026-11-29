import {encodeClock} from '@nu54/protocol';
import {
  boardClockAt, boardClockSaid, boardClockSentences, claimBoardSessions, closeBoardSessions, closeOwnedBoardSessions, orderClock, phoneClock, phoneClockAgrees, walletClock,
  type BoardSessionOwner,
} from '../src/wallet/boardClock';
import {OwnerSession} from '../src/wallet/ownerSession';
import {day, real, seconds, settle, shown, stops, world} from './fixtures/clockBoard';

// The phone's side of the board's clock command (packages/protocol/v2/transport.md, "The `clock` command"), against
// the stand-in of the board in fixtures/clockBoard.ts.

beforeEach(() => { jest.useFakeTimers({now: real * 1000}); });
afterEach(() => {
  jest.useRealTimers();
  for (const stop of stops.splice(0)) stop();
  orderClock.begin({});
  walletClock.begin({});
  phoneClock.network = undefined;
});

describe('the time is sent once, first, and read after the handshake', () => {
  test('the first message of the session carries the time the phone read after the handshake, and 90 seconds to run', async () => {
    const w = world({lag: 3 * 3600, handshake: [4]});
    await settle(w.session.connect('board'));
    const [sent] = w.clocks();
    expect(w.heard()).toEqual([['clock:81']]);
    expect(sent.payload).toEqual(encodeClock(BigInt(real + 4)));
    expect(sent.expires).toBe(BigInt(real + 4 + 90));
    // Result 1: the board is at the phone's time, and the interval is the phone's: the session's age and 5 seconds.
    expect(w.earliest()).toBe(seconds());
    expect(w.latest() - w.earliest()).toBe(4 + 5);
    expect(w.session.timeTold).toBe(true);
    expect(w.said).toEqual([]);
  });

  test('a board that was off for hours answers its owner again once it was told the time', async () => {
    // Before this command, and without it: the board ends the session at its first request (210 seconds is the most).
    const without = world({lag: 3 * 3600}, 'unknown');
    await settle(without.session.connect('board'));
    await expect(settle(without.session.status())).rejects.toThrow('OWNER_DISCONNECTED');
    const w = world({lag: 3 * 3600});
    await settle(w.session.connect('board'));
    expect((await settle(w.session.status())).state).toBe('active');
    expect(w.heard()).toEqual([['clock:81', 'manage:3']]);
  });

  test('it is never sent again later in the session', async () => {
    const w = world({lag: 600});
    await settle(w.session.connect('board'));
    for (let n = 0; n < 5; n++) await settle(w.session.status());
    await jest.advanceTimersByTimeAsync(30_000);
    await settle(w.session.status());
    expect(w.clocks()).toHaveLength(1);
    expect(w.heard()[0][0]).toBe('clock:81');
  });

  test('a session that is already older than any board accepts does not send it', async () => {
    const w = world({}, () => new Promise(resolve => setTimeout(() => resolve('agrees'), 70_000)));
    await settle(w.session.connect('board'));
    expect((await settle(w.session.status())).state).toBe('active');
    expect(w.clocks()).toHaveLength(0);
  });
});

describe('the phone does not send what it must not', () => {
  test('nothing is sent while the phone cannot compare its clock with network time', async () => {
    const w = world({}, 'unknown');
    await settle(w.session.connect('board'));
    expect((await settle(w.session.status())).state).toBe('active');
    expect(w.heard()).toEqual([['manage:3']]);
    expect(w.said).toEqual([]);
    expect(w.session.timeTold).toBe(false);
  });

  test('a failing comparison counts as one that cannot tell', async () => {
    const w = world({}, async () => { throw new Error('offline'); });
    await settle(w.session.connect('board'));
    expect((await settle(w.session.status())).state).toBe('active');
    expect(w.clocks()).toHaveLength(0);
  });

  test('a phone whose clock differs from network time sends nothing and says so, and the session goes on', async () => {
    const w = world({}, 'differs');
    await settle(w.session.connect('board'));
    expect((await settle(w.session.status())).state).toBe('active');
    expect(w.clocks()).toHaveLength(0);
    expect(w.said).toEqual(['phone-clock']);
  });

  test('a session that is not the registered owner\'s of a spending board never asks and never sends', async () => {
    // Registration, recovery, and every board this phone does not hold as its spending wallet.
    const w = world({}, 'agrees', false);
    await settle(w.session.connect('board'));
    expect((await settle(w.session.status())).state).toBe('active');
    expect(w.asked).not.toHaveBeenCalled();
    expect(w.heard()).toEqual([['manage:3']]);
    expect(w.said).toEqual([]);
  });

  test('this build has no source of network time, so by itself it tells no board the time', async () => {
    expect(phoneClock.network).toBeUndefined();
    const w = world(), session = w.built();
    await settle(session.connect('board'));
    expect((await settle(session.status())).state).toBe('active');
    expect(w.clocks()).toHaveLength(0);
  });
});

describe('result 2: not ahead', () => {
  test.each([
    ['the board is at the phone\'s time', 0, 5],
    ['the phone is less than 3 seconds ahead of the board', 2, 8],
    ['the phone is behind the board', -30, 5],
  ])('%s: nothing moves, the phone does not send again, and the session goes on', async (_, lag, offset) => {
    const w = world({lag, offset, handshake: [0]});
    const before = w.earliest();
    await settle(w.session.connect('board'));
    expect(w.b.results.at(-1)).toBe(2);
    expect(w.earliest() - seconds()).toBe(before - real);
    expect(w.session.timeTold).toBe(true);
    expect((await settle(w.session.status())).state).toBe('active');
    expect(w.heard()).toEqual([['clock:81', 'manage:3']]);
    expect(shown()).toBeUndefined();
  });

  test('a time that is not ahead still brings a wide interval down, which is result 1', async () => {
    const w = world({lag: 0, offset: 60});
    await settle(w.session.connect('board'));
    expect(w.b.results.at(-1)).toBe(1);
    expect(w.earliest()).toBe(seconds());
    expect(w.latest() - w.earliest()).toBe(1 + 5); // the session's age and the phone's 5 seconds
    expect((await settle(w.session.status())).state).toBe('active');
  });
});

describe('result 3: the time is at or after the end of the permit', () => {
  test('the customer reads that the permit has ended, nothing moves, and the session goes on', async () => {
    const w = world({lag: 100, end: real - 50});
    await settle(w.session.connect('board'));
    expect(w.b.results.at(-1)).toBe(3);
    expect(w.earliest()).toBe(seconds() - 100);
    expect(w.said).toEqual(['permit-ended']);
    expect(w.session.timeTold).toBe(false);
    expect((await settle(w.session.status())).state).toBe('active');
    expect(w.heard()).toEqual([['clock:81', 'manage:3']]);
    // The sentence is for the customer to read: it stays when the session is closed, until the next one begins.
    w.session.close();
    expect(shown()).toBe('permit-ended');
    await settle(world({}, 'unknown').session.connect('board'));
    expect(shown()).toBeUndefined();
  });
});

describe('result 4: too late in the session', () => {
  test('one new session is opened and the time is sent first there', async () => {
    const w = world({lag: 600, limit: 3, handshake: [5, 1]});
    await settle(w.session.connect('board'));
    expect(w.heard()).toEqual([['clock:81'], ['clock:81']]);
    expect(w.earliest()).toBe(seconds());
    expect(w.session.timeTold).toBe(true);
    expect((await settle(w.session.status())).state).toBe('active');
  });

  test('a second one is the board\'s matter: no third session, and the operation is tried as before', async () => {
    const w = world({lag: 100, limit: 3, handshake: [5]});
    await settle(w.session.connect('board'));
    expect(w.heard()).toEqual([['clock:81'], ['clock:81']]);
    expect(w.earliest()).toBe(seconds() - 100);
    expect(w.session.timeTold).toBe(false);
    expect((await settle(w.session.status())).state).toBe('active');
    expect(w.said).toEqual([]);
  });
});

describe('result 5: the board waits for its button', () => {
  test('the customer is asked to press, nothing is sent while the board waits, and a new session confirms the time', async () => {
    const w = world({lag: 3 * day});
    const connecting = w.session.connect('board');
    await jest.advanceTimersByTimeAsync(10_000);
    expect(w.said).toEqual(['button']);
    expect(w.b.prompts).toBe(1);
    w.press();
    expect(w.earliest()).toBe(seconds());
    // The board says nothing of the press. The phone keeps still until the request has run out by its own word.
    await jest.advanceTimersByTimeAsync(60_000);
    expect(w.heard()).toEqual([['clock:81']]);
    await settle(connecting);
    expect(w.heard()).toEqual([['clock:81'], ['clock:81']]);
    expect(w.b.results.at(-1)).toBe(2);
    expect(w.session.timeTold).toBe(true);
    expect(w.said).toEqual(['button', undefined]);
    expect((await settle(w.session.status())).state).toBe('active');
    expect(w.b.prompts).toBe(1);
  });

  test('without the press the board ends its wait, the phone asks once more and then says the button did not come', async () => {
    const w = world({lag: 3 * day});
    await settle(w.session.connect('board'));
    // The second answer is 5 again. The board waits again, so the session that goes on is a third one, without the time.
    expect(w.heard()).toEqual([['clock:81'], ['clock:81'], []]);
    expect(w.said).toEqual(['button', 'button-missed']);
    expect(w.earliest()).toBe(seconds() - 3 * day);
    // The operation is tried as before this command existed. On a board this late it ends as it did then.
    await expect(settle(w.session.status())).rejects.toThrow('OWNER_DISCONNECTED');
  });

  test('a board that asks for its button for every move still serves the session when the button never comes', async () => {
    const w = world({lag: 30, free: 0});
    await settle(w.session.connect('board'));
    expect(w.said).toEqual(['button', 'button-missed']);
    expect((await settle(w.session.status())).state).toBe('active');
    expect(w.heard()).toEqual([['clock:81'], ['clock:81'], ['manage:3']]);
  });

  test('SW2 ends the board\'s wait without a word, so the phone waits the request out and then says the button did not come', async () => {
    const w = world({lag: 30, free: 0});
    const connecting = w.session.connect('board');
    await jest.advanceTimersByTimeAsync(5000);
    w.refuse();
    // The board ended its session; its Bluetooth link stays, and nothing tells the phone. It must not write to find out.
    await jest.advanceTimersByTimeAsync(60_000);
    expect(w.heard()).toEqual([['clock:81']]);
    expect(shown()).toBe('button');
    await settle(connecting);
    expect(seconds() - real).toBeGreaterThan(90);
    expect(w.said).toEqual(['button', 'button-missed']);
    expect((await settle(w.session.status())).state).toBe('active');
  });

  test('a Bluetooth link that is lost during the wait is seen, and the phone asks again at once', async () => {
    const w = world({lag: 30, free: 0});
    const connecting = w.session.connect('board');
    await jest.advanceTimersByTimeAsync(5000);
    w.drop();
    await settle(connecting);
    expect(seconds() - real).toBeLessThan(15);
    expect(w.heard()).toEqual([['clock:81'], ['clock:81'], []]);
    expect(w.said).toEqual(['button', 'button-missed']);
  });

  test('closing the session during the wait ends it, opens no other, and takes the sentence back', async () => {
    const w = world({lag: 3 * day});
    const connecting = w.session.connect('board');
    connecting.catch(() => {});
    await jest.advanceTimersByTimeAsync(10_000);
    expect(shown()).toBe('button');
    // As when the app leaves the foreground while the customer walks to the board.
    w.session.close();
    expect(shown()).toBeUndefined();
    await expect(settle(connecting)).rejects.toThrow('OWNER_DISCONNECTED');
    expect(w.b.links).toHaveLength(1);
    expect(w.b.wait).toBeUndefined();
    expect(w.said).toEqual(['button', undefined]);
  });

  test('closing the session while the next link is still connecting gives that link back and opens no session', async () => {
    const w = world({lag: 3 * day, bluetooth: 3});
    const connecting = w.session.connect('board');
    connecting.catch(() => {});
    await jest.advanceTimersByTimeAsync(10_000);
    w.drop();
    await jest.advanceTimersByTimeAsync(1500);
    expect(w.b.connects).toBe(2);
    w.session.close();
    await expect(settle(connecting)).rejects.toThrow('OWNER_DISCONNECTED');
    expect(w.b.links).toHaveLength(1);
    expect(w.b.radio).toBe(false);
    expect(shown()).toBeUndefined();
  });

  test('when no session can be opened after the wait, the sentence is gone and the failure is not that of a missing permit', async () => {
    const w = world({lag: 3 * day});
    const connecting = w.session.connect('board');
    connecting.catch(() => {});
    await jest.advanceTimersByTimeAsync(10_000);
    expect(shown()).toBe('button');
    w.b.deaf = true;
    await expect(settle(connecting)).rejects.toThrow('OWNER_DISCONNECTED');
    expect(shown()).toBeUndefined();
    expect(w.said).toEqual(['button', undefined]);
    // WalletHome reads a session that came no further than Bluetooth, and that the app did not end itself, as "the
    // operator's permit is missing" (`permitRefused`). This board had answered.
    expect(w.session.reached).toBe('board');
  });

  test('a board that takes no session at the first try still reads as one without a permit', async () => {
    const w = world({deaf: true});
    await expect(settle(w.session.connect('board'))).rejects.toThrow('OWNER_DISCONNECTED');
    expect(w.session.reached).toBe('bluetooth');
    expect(w.session.permitRefused).toBe(true);
  });

  test('a board that had answered once and then takes no session does not read as one without a permit', async () => {
    const w = world({lag: 3 * day});
    const connecting = w.session.connect('board');
    connecting.catch(() => {});
    await jest.advanceTimersByTimeAsync(10_000);
    w.b.deaf = true;
    await expect(settle(connecting)).rejects.toThrow('OWNER_DISCONNECTED');
    expect(w.session.permitRefused).toBe(false);
  });
});

describe('a session the app itself ended while the handshake ran says nothing about the permit', () => {
  // Bluetooth is connected and the handshake takes three seconds: `reached` is 'bluetooth' all that time.
  const handshaking = async (w: ReturnType<typeof world>, connect: () => Promise<void>) => {
    const connecting = connect();
    connecting.catch(() => {});
    await jest.advanceTimersByTimeAsync(1000);
    expect([w.b.radio, w.b.links.length, w.session.reached]).toEqual([true, 0, 'bluetooth']);
    return {connecting}; // not the promise itself, which the caller would wait for
  };

  test('its page was left', async () => {
    const w = world({handshake: [3]}), page: BoardSessionOwner = new Set();
    const {connecting} = await handshaking(w, () => claimBoardSessions(page, () => w.session.connect('board')));
    closeOwnedBoardSessions(page);
    await expect(settle(connecting)).rejects.toThrow('OWNER_DISCONNECTED');
    expect(w.session.reached).toBe('bluetooth');
    expect(w.session.permitRefused).toBe(false);
  });

  test('its side went away or the app went to the background', async () => {
    const w = world({handshake: [3]});
    const {connecting} = await handshaking(w, () => w.session.connect('board'));
    closeBoardSessions('orders');
    await expect(settle(connecting)).rejects.toThrow('OWNER_DISCONNECTED');
    expect(w.session.permitRefused).toBe(false);
  });

  test('the code that opened it closed it', async () => {
    const w = world({handshake: [3]});
    const {connecting} = await handshaking(w, () => w.session.connect('board'));
    w.session.close();
    await expect(settle(connecting)).rejects.toThrow('OWNER_DISCONNECTED');
    expect(w.session.permitRefused).toBe(false);
  });

  test('another request took the board', async () => {
    const w = world({handshake: [3, 0]});
    const {connecting} = await handshaking(w, () => w.session.connect('board'));
    const next = w.another({}, false);
    await settle(next.connect('board'));
    await expect(settle(connecting)).rejects.toThrow('BOARD_TAKEN');
    expect(w.session.reached).toBe('bluetooth');
    expect(w.session.permitRefused).toBe(false);
    next.close();
  });
});

describe('a session the board ends, which the phone sees only at its next write or by silence', () => {
  test('without an answer: a board that does not take the command gets a session without it, after 6 seconds of silence', async () => {
    const w = world({takes: false});
    await settle(w.session.connect('board'));
    expect(seconds() - real).toBeGreaterThanOrEqual(6);
    expect(seconds() - real).toBeLessThan(10);
    expect((await settle(w.session.status())).state).toBe('active');
    expect(w.heard()).toEqual([['clock:81'], ['manage:3']]);
    expect(w.said).toEqual([]);
  });

  test('without an answer: a phone more than 90 seconds behind the board is cut off and goes on without the time', async () => {
    const w = world({lag: -200});
    await settle(w.session.connect('board'));
    expect(w.heard()).toEqual([[], []]);
    expect(w.b.links).toHaveLength(2);
    expect(w.said).toEqual([]);
    // The session is there for the operation. Its 90-second request has ended by this board's time, as it had before.
    await expect(settle(w.session.status())).rejects.toThrow('OWNER_DISCONNECTED');
  });

  test('a board that neither answers nor ends the session is left after 6 seconds', async () => {
    const w = world({silent: true});
    await settle(w.session.connect('board'));
    expect(seconds() - real).toBeLessThan(10);
    expect((await settle(w.session.status())).state).toBe('active');
    expect(w.heard()).toEqual([['clock:81'], ['manage:3']]);
  });

  test('after the answer: the board ended the session for a certificate not valid yet, the first request is refused, and one new session takes it', async () => {
    // Issued two seconds after the board's latest possible time: the session may tell the time and nothing else.
    const w = world({lag: 0, offset: 1, certificate: [real + 2, real + day], handshake: [0, 2]});
    await settle(w.session.connect('board'));
    // The board answered and ended its session. Its Bluetooth link is up and it said nothing more: the phone knows nothing yet.
    expect(w.heard()).toEqual([['clock:81']]);
    expect(w.b.radio).toBe(true);
    expect((await settle(w.session.status())).state).toBe('active');
    // The request reached no session the first time. The new one was told the time first, then asked the same.
    expect(w.heard()).toEqual([['clock:81'], ['clock:81', 'manage:3']]);
    expect((await settle(w.session.status())).state).toBe('active');
    expect(w.b.links).toHaveLength(2);
  });

  test('after the answer, twice: one new session and no more, and the request fails as it does without a session', async () => {
    const w = world({lag: 0, offset: 1, certificate: [real + 1000, real + day], handshake: [0]});
    await settle(w.session.connect('board'));
    await expect(settle(w.session.status())).rejects.toThrow('OWNER_DISCONNECTED');
    expect(w.heard()).toEqual([['clock:81'], ['clock:81']]);
    await expect(settle(w.session.status())).rejects.toThrow();
    expect(w.b.links).toHaveLength(2);
  });

  test('only the first request after the answer is asked again: a session that ends later stays ended', async () => {
    const w = world({lag: 600});
    await settle(w.session.connect('board'));
    expect((await settle(w.session.status())).state).toBe('active');
    w.end();
    await expect(settle(w.session.status())).rejects.toThrow('OWNER_DISCONNECTED');
    expect(w.b.links).toHaveLength(1);
  });

  test('a first request that fails with a lost link, not a refusal, is not asked again: the board may have had it', async () => {
    const w = world({lag: 600});
    await settle(w.session.connect('board'));
    w.b.radio = false;
    await expect(settle(w.session.status())).rejects.toThrow('OWNER_DISCONNECTED');
    expect(w.b.links).toHaveLength(1);
    expect(w.b.connects).toBe(1);
  });

  test('a session that told no time is not opened again when its first request is refused', async () => {
    const w = world({}, 'unknown');
    await settle(w.session.connect('board'));
    w.end();
    await expect(settle(w.session.status())).rejects.toThrow('OWNER_DISCONNECTED');
    expect(w.b.links).toHaveLength(1);
  });

  test('a certificate issued while the board was off opens the session once the board has the time', async () => {
    const w = world({lag: 2 * 3600, certificate: [real - 3600, real + day]});
    await settle(w.session.connect('board'));
    expect((await settle(w.session.status())).state).toBe('active');
    expect(w.heard()).toEqual([['clock:81', 'manage:3']]);
  });
});

describe('connecting to the same board again', () => {
  test('the phone waits for its Bluetooth to let go of the old link before it asks for the next', async () => {
    const w = world({lag: 600, limit: 3, handshake: [5, 1], letGo: 400});
    await settle(w.session.connect('board'));
    expect(w.b.connects).toBe(2);
    expect(w.heard()).toEqual([['clock:81'], ['clock:81']]);
    expect((await settle(w.session.status())).state).toBe('active');
  });

  test('a first try that meets the end of the old link is made once more', async () => {
    const w = world({lag: 600, limit: 3, handshake: [5, 1], letGo: 900});
    await settle(w.session.connect('board'));
    expect(w.b.connects).toBe(3);
    expect(w.heard()).toEqual([['clock:81'], ['clock:81']]);
    expect((await settle(w.session.status())).state).toBe('active');
  });

  test('and only once more: a board that went away fails the connection after two tries, not as a missing permit', async () => {
    const w = world({lag: 3 * day});
    const connecting = w.session.connect('board');
    connecting.catch(() => {});
    await jest.advanceTimersByTimeAsync(10_000);
    w.b.away = true;
    await expect(settle(connecting)).rejects.toThrow('status 133');
    expect(w.b.connects).toBe(3);
    expect(w.session.reached).toBe('board');
    expect(shown()).toBeUndefined();
  });

  test('a link that Bluetooth opened and the board then refused is not asked for a second time', async () => {
    const w = world({lag: 3 * day});
    const connecting = w.session.connect('board');
    connecting.catch(() => {});
    await jest.advanceTimersByTimeAsync(10_000);
    w.b.deaf = true;
    await expect(settle(connecting)).rejects.toThrow('OWNER_DISCONNECTED');
    expect(w.b.connects).toBe(2);
  });
});

describe('the comparison with network time', () => {
  const at = (network: number, took = 0) => {
    let now = real * 1000;
    return phoneClockAgrees(async () => { now += took; return network; }, 4000, () => now);
  };
  test('within 5 seconds the phone\'s clock agrees', async () => {
    for (const off of [0, 5000, -5000, 1234]) expect(await at(real * 1000 + off)).toBe('agrees');
  });
  test('more than 5 seconds ahead or behind it differs', async () => {
    for (const off of [5001, -5001, 60_000, -3 * day * 1000]) expect(await at(real * 1000 + off)).toBe('differs');
    expect(await at(real * 1000 + 9000, 3000)).toBe('differs');
  });
  test('an answer that took too long to say which, a silent source and no source cannot tell', async () => {
    expect(await at(real * 1000 - 4000, 3000)).toBe('unknown');
    expect(await at(real * 1000 + 6000, 3000)).toBe('unknown');
    expect(await at(real * 1000 + 4000, 3000)).toBe('agrees');
    expect(await at(Number.NaN)).toBe('unknown');
    expect(await phoneClockAgrees(undefined)).toBe('unknown');
    expect(await phoneClockAgrees(async () => { throw new Error('offline'); })).toBe('unknown');
    const waiting = phoneClockAgrees(() => new Promise(() => {}), 4000);
    await jest.advanceTimersByTimeAsync(4000);
    expect(await waiting).toBe('unknown');
  });
  test('a source bound to the build is the one a session asks', async () => {
    phoneClock.network = async () => Date.now() + 9000;
    const w = world();
    await settle(w.built().connect('board'));
    expect(w.clocks()).toHaveLength(0);
    expect(shown()).toBe('phone-clock');
    phoneClock.network = async () => Date.now() + 1000;
    const next = world({lag: 600});
    await settle(next.built().connect('board'));
    expect(next.clocks()).toHaveLength(1);
    expect(shown()).toBeUndefined();
  });
});

describe('what the customer reads', () => {
  test('each sentence is one Korean sentence without a code, a number of a command or a result', () => {
    for (const sentence of Object.values(boardClockSentences)) {
      expect(sentence).toMatch(/[가-힣]/);
      expect(sentence.match(/[.!?]/g)).toHaveLength(1);
      expect(sentence).not.toMatch(/0x|[A-Z_]{4,}|clock|result|[0-9]{2}/i);
    }
  });

  test('a sentence belongs to the session it is about and to the side that session was opened on', () => {
    const orders = boardClockAt('orders'), wallet = boardClockAt('wallet'), first = {}, second = {};
    orders.say('button', first);
    expect(boardClockSaid('orders')).toMatchObject({notice: 'button', by: first});
    expect(boardClockSaid('wallet')).toBeUndefined();
    // Another session takes nothing back that it did not say; the one that said it does.
    orders.say(undefined, second);
    expect(boardClockSaid('orders')?.notice).toBe('button');
    orders.say(undefined, first);
    expect(boardClockSaid('orders')).toBeUndefined();
    // A session that begins forgets what an earlier one left at its own side, and only there.
    orders.say('permit-ended', first);
    wallet.say('phone-clock', first);
    wallet.begin(second);
    expect(boardClockSaid('wallet')).toBeUndefined();
    expect(boardClockSaid('orders')?.notice).toBe('permit-ended');
    orders.begin(second);
    expect(boardClockSaid('orders')).toBeUndefined();
  });

  test('a session that names no place speaks at the order screens, and one of the wallet screens speaks there', async () => {
    phoneClock.network = async () => Date.now() + 9000;
    const w = world();
    await settle(w.built().connect('board'));
    expect(boardClockSaid('orders')?.notice).toBe('phone-clock');
    expect(boardClockSaid('wallet')).toBeUndefined();
    orderClock.begin({});
    await settle(new OwnerSession(w.ble, w.native, w.profile, true, walletClock).connect('board'));
    expect(boardClockSaid('wallet')?.notice).toBe('phone-clock');
    expect(boardClockSaid('orders')).toBeUndefined();
  });
});

describe('a session that is closed, or that another session takes the board from, does nothing more', () => {
  test('a new session takes the board: the one that was waiting ends at once, says nothing more and never ends the new link', async () => {
    const w = world({lag: 30, free: 0});
    const first = w.session.connect('board');
    first.catch(() => {});
    await jest.advanceTimersByTimeAsync(10_000);
    expect(shown()).toBe('button');
    // The customer starts something else with the board: another session of the same phone.
    const next = w.another({}, false);
    const taking = next.connect('board');
    const at = Date.now();
    // Said apart from a link that was lost: what tries again after a lost link must not after this.
    await expect(settle(first)).rejects.toThrow('BOARD_TAKEN');
    expect(Date.now() - at).toBeLessThan(200);
    expect(w.session.taken).toBe(true);
    expect(shown()).toBeUndefined();
    await settle(taking);
    const letGo = w.b.disconnects;
    // The first session's wait would have run out here, and it would have connected again.
    await jest.advanceTimersByTimeAsync(120_000);
    w.session.close();
    expect(w.b.disconnects).toBe(letGo);
    expect(w.b.radio).toBe(true);
    expect(w.b.links).toHaveLength(2);
    expect(shown()).toBeUndefined();
    expect((await settle(next.status())).state).toBe('active');
  });

  test('a session that was closed before it held the link does not tell Bluetooth to let go of another\'s', async () => {
    const w = world({lag: 30, free: 0});
    const first = w.session.connect('board');
    first.catch(() => {});
    await jest.advanceTimersByTimeAsync(10_000);
    // The second session takes the board, and is closed while it still waits for the first link to be let go.
    const second = w.another({}, false);
    const taking = second.connect('board');
    taking.catch(() => {});
    await jest.advanceTimersByTimeAsync(100);
    expect(w.b.disconnects).toBe(1);
    second.close();
    await expect(settle(taking)).rejects.toThrow('OWNER_DISCONNECTED');
    expect(w.b.disconnects).toBe(1);
    expect(w.b.connects).toBe(1);
  });

  test('a session closed while its Bluetooth still connects leaves the link of the session that took the board since', async () => {
    const w = world({bluetooth: 3}, 'unknown');
    const first = w.session.connect('board');
    first.catch(() => {});
    await jest.advanceTimersByTimeAsync(1000);
    w.session.close();
    const next = w.another({}, false);
    const taking = next.connect('board');
    await expect(settle(first)).rejects.toThrow('OWNER_DISCONNECTED');
    await settle(taking);
    expect(w.b.disconnects).toBe(1);
    expect((await settle(next.status())).state).toBe('active');
  });

  test('closing ends the wait for the comparison with network time at once', async () => {
    const w = world({}, () => new Promise(resolve => setTimeout(() => resolve('agrees'), 70_000)));
    const connecting = w.session.connect('board');
    connecting.catch(() => {});
    await jest.advanceTimersByTimeAsync(2000);
    w.session.close();
    await expect(settle(connecting)).rejects.toThrow('OWNER_DISCONNECTED');
    expect(Date.now() - real * 1000).toBeLessThan(2200);
    expect(w.clocks()).toHaveLength(0);
  });

  test('closing ends the wait for an answer that does not come at once, and nothing is opened after it', async () => {
    const w = world({silent: true});
    const connecting = w.session.connect('board');
    connecting.catch(() => {});
    await jest.advanceTimersByTimeAsync(2000);
    w.session.close();
    await expect(settle(connecting)).rejects.toThrow('OWNER_DISCONNECTED');
    expect(Date.now() - real * 1000).toBeLessThan(2200);
    await jest.advanceTimersByTimeAsync(30_000);
    expect(w.b.connects).toBe(1);
  });

  test('closing ends the pause before the next link at once, and that link is never asked for', async () => {
    const w = world({lag: 600, limit: 3, handshake: [5, 1]});
    const connecting = w.session.connect('board');
    connecting.catch(() => {});
    await jest.advanceTimersByTimeAsync(5200);
    expect(w.b.results).toEqual([4]);
    w.session.close();
    await expect(settle(connecting)).rejects.toThrow('OWNER_DISCONNECTED');
    expect(Date.now() - real * 1000).toBeLessThan(5400);
    await jest.advanceTimersByTimeAsync(30_000);
    expect(w.b.connects).toBe(1);
  });

  test('a screen whose call opened the session closes it while it tells the time, and has nothing to close once it is through', async () => {
    const w = world({lag: 3 * day});
    const screen: BoardSessionOwner = new Set(), other: BoardSessionOwner = new Set();
    const connecting = claimBoardSessions(screen, () => w.session.connect('board'));
    connecting.catch(() => {});
    await jest.advanceTimersByTimeAsync(10_000);
    expect(shown()).toBe('button');
    closeOwnedBoardSessions(other);
    await jest.advanceTimersByTimeAsync(1000);
    expect(shown()).toBe('button');
    closeOwnedBoardSessions(screen);
    await expect(settle(connecting)).rejects.toThrow('OWNER_DISCONNECTED');
    expect(shown()).toBeUndefined();
    const fine = world({lag: 600}), page: BoardSessionOwner = new Set();
    await settle(claimBoardSessions(page, () => fine.session.connect('board')));
    expect(page.size).toBe(0);
  });

  test('a screen that was left starts nothing more: a request of it that had waited its turn is closed as it begins', async () => {
    const w = world({lag: 600});
    const page: BoardSessionOwner = new Set();
    closeOwnedBoardSessions(page);
    // As a board page's request that boardTurn lets through after the page is gone.
    await expect(settle(claimBoardSessions(page, () => w.session.connect('board')))).rejects.toThrow('OWNER_DISCONNECTED');
    expect(w.b.connects).toBe(0);
    expect(w.b.links).toHaveLength(0);
  });

  test('a request of a screen that was left does not take the board from the session that has it', async () => {
    const w = world({lag: 0});
    const holding = w.another({}, false);
    await settle(holding.connect('board'));
    const page: BoardSessionOwner = new Set();
    closeOwnedBoardSessions(page);
    await expect(settle(claimBoardSessions(page, () => w.session.connect('board')))).rejects.toThrow('OWNER_DISCONNECTED');
    expect(holding.taken).toBe(false);
    expect(w.b.connects).toBe(1);
    expect(w.b.disconnects).toBe(0);
    expect((await settle(holding.status())).state).toBe('active');
  });

  test('the side a session belongs to closes it while it tells the time', async () => {
    const w = world({lag: 3 * day});
    const connecting = w.session.connect('board');
    connecting.catch(() => {});
    await jest.advanceTimersByTimeAsync(10_000);
    expect(shown()).toBe('button');
    closeBoardSessions('orders');
    await expect(settle(connecting)).rejects.toThrow('OWNER_DISCONNECTED');
    expect(shown()).toBeUndefined();
    await jest.advanceTimersByTimeAsync(120_000);
    expect(w.b.links).toHaveLength(1);
    expect(shown()).toBeUndefined();
    // A session that is through with the clock is its caller's again: the screens do not close it.
    const fine = world({lag: 600});
    await settle(fine.session.connect('board'));
    closeBoardSessions('orders');
    expect((await settle(fine.session.status())).state).toBe('active');
  });

  test('the same goes for the session that tells the time again after a refused request', async () => {
    const w = world({lag: 0, offset: 1, certificate: [real + 2, real + day], handshake: [0, 2]});
    await settle(w.session.connect('board'));
    // The new session will find a board that asks for its button.
    Object.assign(w.b, {certificate: undefined, lag: 3 * day});
    const asking = w.session.status();
    asking.catch(() => {});
    await jest.advanceTimersByTimeAsync(10_000);
    expect(shown()).toBe('button');
    closeBoardSessions('orders');
    await expect(settle(asking)).rejects.toThrow('OWNER_DISCONNECTED');
    expect(shown()).toBeUndefined();
  });

  test('when that second telling fails by itself, the request to press the button is taken back without the caller closing', async () => {
    const w = world({lag: 0, offset: 1, certificate: [real + 2, real + day], handshake: [0, 2]});
    await settle(w.session.connect('board'));
    Object.assign(w.b, {certificate: undefined, lag: 3 * day});
    const asking = w.session.status();
    asking.catch(() => {});
    await jest.advanceTimersByTimeAsync(10_000);
    expect(shown()).toBe('button');
    w.b.deaf = true;
    await expect(settle(asking)).rejects.toThrow('OWNER_DISCONNECTED');
    expect(shown()).toBeUndefined();
  });
});

test('a session that another took while it told the time again after a refused request opens nothing more', async () => {
  // The board ended this session after its answer: the next request is refused and asked again in a new session,
  // which finds a board that asks for its button and would connect once more when that wait is over.
  const w = world({lag: 0, offset: 1, certificate: [real + 2, real + day], handshake: [0, 2]});
  await settle(w.session.connect('board'));
  Object.assign(w.b, {certificate: undefined, lag: 3 * day});
  const asking = w.session.status();
  asking.catch(() => {});
  await jest.advanceTimersByTimeAsync(10_000);
  expect(shown()).toBe('button');
  const next = w.another({}, false);
  await settle(next.connect('board'));
  await expect(settle(asking)).rejects.toThrow('BOARD_TAKEN');
  expect(shown()).toBeUndefined();
  const {connects, disconnects} = w.b;
  await jest.advanceTimersByTimeAsync(120_000);
  expect(w.b.connects).toBe(connects);
  expect(w.b.disconnects).toBe(disconnects);
  expect(w.b.radio).toBe(true);
  // A request made of the session after that reaches no board either.
  await expect(settle(w.session.status())).rejects.toThrow();
  expect(w.b.connects).toBe(connects);
});

test('of two requests that wait for the board at once, the later one has it and the earlier one opens nothing', async () => {
  const w = world({lag: 0});
  const holding = w.another({}, false);
  await settle(holding.connect('board'));
  // Two requests one right after the other: the first is still waiting for the link to be let go when the second comes.
  const earlier = w.another({}, false), later = w.another({}, false);
  const first = earlier.connect('board');
  first.catch(() => {});
  await jest.advanceTimersByTimeAsync(100);
  const second = later.connect('board');
  await expect(settle(first)).rejects.toThrow('BOARD_TAKEN');
  await settle(second);
  const {connects, disconnects} = w.b;
  await jest.advanceTimersByTimeAsync(30_000);
  expect(later.taken).toBe(false);
  expect(w.b.connects).toBe(connects);
  expect(w.b.disconnects).toBe(disconnects);
  expect((await settle(later.status())).state).toBe('active');
});

test('a session that its caller closed, or whose link was lost, ends as before: with a lost link', async () => {
  const w = world({lag: 3 * day});
  const connecting = w.session.connect('board');
  connecting.catch(() => {});
  await jest.advanceTimersByTimeAsync(10_000);
  w.session.close();
  await expect(settle(connecting)).rejects.toThrow('OWNER_DISCONNECTED');
  expect(w.session.taken).toBe(false);
});

test('a closed session says nothing, whatever it was in the middle of', async () => {
  const w = world({lag: 600});
  await settle(w.session.connect('board'));
  w.session.close();
  // The answer of the board may arrive in the same moment as the close; what follows it must not reach the screen.
  (w.session as unknown as {say(notice: string): void}).say('button');
  expect(shown()).toBeUndefined();
  expect(w.said).toEqual([]);
});

describe('an iPhone', () => {
  test('a write the board refused reads as refused there too, and the first request is asked again in a new session', async () => {
    const w = world({ios: true, lag: 0, offset: 1, certificate: [real + 2, real + day], handshake: [0, 2]});
    await settle(w.session.connect('board'));
    expect((await settle(w.session.status())).state).toBe('active');
    expect(w.heard()).toEqual([['clock:81'], ['clock:81', 'manage:3']]);
  });

  test('a link that is gone does not', async () => {
    const w = world({ios: true, lag: 600});
    await settle(w.session.connect('board'));
    w.b.radio = false;
    await expect(settle(w.session.status())).rejects.toThrow('OWNER_DISCONNECTED');
    expect(w.b.connects).toBe(1);
  });
});

describe('what is said about a board, through a search that tries several', () => {
  // pickupBoard.ts tries the boards near the phone in turn, each in a session of its own; the search is the request.
  const inSearch = {begin: () => {}};

  test('a board that is not this phone\'s does not wipe what was said about its own, and its own board reached again does', async () => {
    const w = world({lag: 100, end: real - 50, strangers: ['other']});
    await settle(w.session.connect('board'));
    w.session.close();
    expect(shown()).toBe('permit-ended');
    await expect(settle(w.another(inSearch).connect('other'))).rejects.toThrow();
    expect(shown()).toBe('permit-ended');
    // The same board again, with a permit that runs: this session reached it and found nothing to say.
    w.b.end = real + 10 * day;
    await settle(w.another(inSearch).connect('board'));
    expect(shown()).toBeUndefined();
  });

  test('a request of its own that reaches no board still starts clean', async () => {
    const w = world({lag: 100, end: real - 50});
    await settle(w.session.connect('board'));
    w.session.close();
    expect(shown()).toBe('permit-ended');
    w.b.away = true;
    await expect(settle(w.another().connect('board'))).rejects.toThrow();
    expect(shown()).toBeUndefined();
  });
});
