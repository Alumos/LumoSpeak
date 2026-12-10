import { describe, expect, it } from 'vitest';
import { routeFor } from './session.svelte.js';
import type { User } from '#lib/api/types.js';

const user: User = {
	id: '1',
	username: 'lumo',
	display_name: 'Lumo',
	avatar_url: '',
	site_role: 'owner'
};

describe('routeFor', () => {
	it('sends everyone to /setup until the site is initialized', () => {
		expect(routeFor('/', { user: null, setupRequired: true })).toBe('/setup');
		expect(routeFor('/setup', { user: null, setupRequired: true })).toBeNull();
	});
	it('sends anonymous visitors to /login', () => {
		expect(routeFor('/', { user: null, setupRequired: false })).toBe('/login');
		expect(routeFor('/login', { user: null, setupRequired: false })).toBeNull();
		expect(routeFor('/register', { user: null, setupRequired: false })).toBeNull();
		expect(routeFor('/r/K7Q2MX', { user: null, setupRequired: false })).toBeNull();
	});
	it('keeps signed-in users out of auth pages', () => {
		expect(routeFor('/login', { user, setupRequired: false })).toBe('/');
		expect(routeFor('/setup', { user, setupRequired: false })).toBe('/');
		expect(routeFor('/register', { user, setupRequired: false })).toBe('/');
		expect(routeFor('/r/K7Q2MX', { user, setupRequired: false })).toBeNull();
		expect(routeFor('/', { user, setupRequired: false })).toBeNull();
	});
	it('keeps members out of /admin', () => {
		const member = { ...user, site_role: 'member' as const };
		expect(routeFor('/admin', { user, setupRequired: false })).toBeNull();
		expect(routeFor('/admin/users', { user: member, setupRequired: false })).toBe('/');
		expect(routeFor('/admin', { user: null, setupRequired: false })).toBe('/login');
	});
});
