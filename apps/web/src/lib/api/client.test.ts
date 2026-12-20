import { describe, expect, it } from 'vitest';
import { ApiError } from './client.js';

describe('ApiError.refused', () => {
	it('trusts coded 4xx from lumo-server', () => {
		expect(new ApiError(404, 'not_found', '').refused).toBe(true);
		expect(new ApiError(409, 'channel_full', '').refused).toBe(true);
		expect(new ApiError(401, 'unauthorized', '').refused).toBe(true);
	});
	it('retries rate limits, CDN pages, server and network errors', () => {
		expect(new ApiError(429, 'rate_limited', '').refused).toBe(false);
		expect(new ApiError(403, 'unknown', '').refused).toBe(false);
		expect(new ApiError(502, 'unknown', '').refused).toBe(false);
		expect(new ApiError(0, 'network', '').refused).toBe(false);
	});
});
