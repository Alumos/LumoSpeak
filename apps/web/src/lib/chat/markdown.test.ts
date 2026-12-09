import { describe, expect, it } from 'vitest';
import { mentions, render } from './markdown.js';

describe('chat markdown', () => {
	it('escapes html before formatting', () => {
		expect(render('<img src=x onerror=alert(1)> **hi**')).toBe(
			'&lt;img src=x onerror=alert(1)&gt; <strong>hi</strong>'
		);
	});
	it('keeps code literal', () => {
		expect(render('`**not bold** <b>`')).toBe('<code>**not bold** &lt;b&gt;</code>');
	});
	it('links urls without trailing punctuation', () => {
		expect(render('看 https://example.com/a?b=1.')).toBe(
			'看 <a href="https://example.com/a?b=1" target="_blank" rel="noopener noreferrer nofollow">https://example.com/a?b=1</a>.'
		);
	});
	it('does not turn javascript: into links', () => {
		expect(render('javascript:alert(1)')).not.toContain('<a');
	});
	it('highlights mentions of me', () => {
		expect(render('@Kiwi 来', 'kiwi')).toContain('mention-me');
		expect(render('@Lumo 来', 'kiwi')).not.toContain('mention-me');
		expect(mentions('哈 @Kiwi', 'Kiwi')).toBe(true);
		expect(mentions('a@Kiwi', 'Kiwi')).toBe(false);
		expect(mentions('@Kiwis', 'Kiwi')).toBe(false);
		expect(render('@Tester B 来', 'Tester B')).toBe(
			'<span class="mention mention-me">@Tester B</span> 来'
		);
		expect(mentions('哈 @tester b', 'Tester B')).toBe(true);
	});
});
