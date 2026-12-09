import { beforeEach, describe, expect, it, vi } from 'vitest';

const peer: Record<string, (msg: unknown, from: string) => void> = {};
const sent: unknown[] = [];
vi.mock('#lib/rtc/session.svelte.js', () => ({
	voice: {
		onPeerData: (topic: string, fn: (msg: unknown, from: string) => void) => (peer[topic] = fn),
		sendData: (_t: string, d: unknown) => void sent.push(d)
	}
}));

const fx = await import('./floaters.svelte.js');

describe('floaters', () => {
	beforeEach(() => {
		fx.floaters.splice(0);
		sent.length = 0;
	});

	it('shows own reactions locally and broadcasts them, throttled', () => {
		fx.react('🔥');
		fx.react('🔥');
		expect(fx.floaters).toHaveLength(1);
		expect(sent).toEqual([{ emoji: '🔥' }]);
	});

	it('ignores unknown emoji and caps what is on screen', () => {
		peer.react({ emoji: '<img>' }, 'u:a');
		expect(fx.floaters).toHaveLength(0);
		for (let i = 0; i < 40; i++) fx.spawn('👍');
		expect(fx.floaters).toHaveLength(30);
		fx.done(fx.floaters[0].id);
		expect(fx.floaters).toHaveLength(29);
	});

	it('throttles each sender separately', () => {
		peer.react({ emoji: '😂' }, 'u:b');
		peer.react({ emoji: '😂' }, 'u:b');
		peer.react({ emoji: '😂' }, 'u:c');
		expect(fx.floaters).toHaveLength(2);
	});
});
