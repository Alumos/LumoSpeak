<script lang="ts">
	import { toast } from 'svelte-sonner';
	import { api, ApiError } from '#lib/api/client.js';
	import type { AdminLogEntry, AuditEntry } from '#lib/api/types.js';
	import { actionName, settingChange, when } from '#lib/admin/format.js';

	interface Row {
		id: string;
		at: number;
		actor: string;
		text: string;
	}
	let rows = $state<Row[]>([]);

	Promise.all([
		api<AdminLogEntry[]>('GET', '/admin/log'),
		api<AuditEntry[]>('GET', '/admin/settings/audit')
	])
		.then(([log, audit]) => {
			rows = [
				...log.map((e) => ({
					id: e.id,
					at: e.at,
					actor: e.actor,
					text: `${actionName(e.action)}「${e.target}」${e.detail ? `：${e.detail}` : ''}`
				})),
				...audit.map((a) => ({
					id: a.id,
					at: a.changed_at,
					actor: a.by,
					text: settingChange(a)
				}))
			].sort((a, b) => b.at - a.at);
		})
		.catch((e: unknown) => toast.error(e instanceof ApiError ? e.message : '加载失败'));
</script>

<h1 class="mb-5 text-lg font-medium">操作记录</h1>
{#if rows.length}
	<ul class="text-sm">
		{#each rows as r (r.id)}
			<li
				class="flex gap-4 border-b border-line py-2 last:border-b-0 max-[639px]:flex-wrap max-[639px]:gap-x-3 max-[639px]:gap-y-0.5"
			>
				<span class="w-24 shrink-0 text-text-3 tabular-nums max-[639px]:w-auto max-[639px]:text-xs">
					{when(r.at)}
				</span>
				<span class="w-20 shrink-0 truncate text-text-2 max-[639px]:w-auto max-[639px]:text-xs">
					{r.actor || '—'}
				</span>
				<span class="min-w-0 flex-1 [overflow-wrap:anywhere] max-[639px]:basis-full">{r.text}</span>
			</li>
		{/each}
	</ul>
{:else}
	<p class="text-sm text-text-3">还没有记录</p>
{/if}
