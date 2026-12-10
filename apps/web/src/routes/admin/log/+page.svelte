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

<h1 class="mb-5 text-[18px] font-medium">操作记录</h1>
{#if rows.length}
	<ul class="text-[13px]">
		{#each rows as r (r.id)}
			<li class="flex gap-4 border-b border-line py-2 last:border-b-0">
				<span class="w-24 shrink-0 text-text-3 tabular-nums">{when(r.at)}</span>
				<span class="w-20 shrink-0 truncate text-text-2">{r.actor || '—'}</span>
				<span class="min-w-0 flex-1">{r.text}</span>
			</li>
		{/each}
	</ul>
{:else}
	<p class="text-[13px] text-text-3">还没有记录</p>
{/if}
