import tailwindcss from '@tailwindcss/vite';
import { defineConfig } from 'vitest/config';
import adapter from '@sveltejs/adapter-static';
import { sveltekit } from '@sveltejs/kit/vite';

// 开发时把后端前缀转发给本地 lumo-server（HTTPS 自签名证书）。容器内开发用 LUMO_DEV_BACKEND=https://lumo-server:7881。
const backend = process.env.LUMO_DEV_BACKEND ?? 'https://localhost:7881';
const proxied = { target: backend, secure: false, changeOrigin: false, ws: true };

export default defineConfig({
	plugins: [
		tailwindcss(),
		sveltekit({
			compilerOptions: {
				// Force runes mode for the project, except for libraries. Can be removed in svelte 6.
				runes: ({ filename }) =>
					filename.split(/[/\\]/).includes('node_modules') ? undefined : true
			},
			// SPA：由 lumo-server 对未知路径返回 200.html
			adapter: adapter({ fallback: '200.html' })
		})
	],
	server: {
		host: process.env.LUMO_DEV_HOST ?? 'localhost',
		proxy: { '/api': proxied, '/ws': proxied, '/rtc': proxied }
	},
	test: {
		expect: { requireAssertions: true },
		projects: [
			{
				extends: './vite.config.ts',
				test: {
					name: 'unit',
					environment: 'node',
					include: ['src/**/*.{test,spec}.{js,ts}'],
					exclude: ['src/**/*.svelte.{test,spec}.{js,ts}']
				}
			}
		]
	}
});
