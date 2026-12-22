<script lang="ts">
	import type { EnvironmentRef } from '@getarcaneapp/types';
	import { Label } from '@getarcaneapp/ui/label';
	import * as RadioGroup from '@getarcaneapp/ui/radio-group';
	import { Spinner } from '@getarcaneapp/ui/spinner';
	import { createQuery } from '@tanstack/svelte-query';

	import ResourceList from '#lib/components/form/resource-list.svelte';
	import * as m from '#lib/paraglide/messages.js';
	import { projectListQuery } from '#lib/query/projects.js';
	import { extractApiErrorMessage } from '#lib/utils/api.js';
	import { hasPermission } from '#lib/utils/auth.js';
	import { environmentScope } from '#lib/utils/environments.js';

	let {
		environments,
		scope = $bindable('all'),
		selected = $bindable([]),
		error = $bindable(null)
	}: {
		environments: EnvironmentRef[];
		scope: 'all' | 'specific';
		selected: string[];
		error: string | null;
	} = $props();

	type ProjectOption = { path: string; name: string; environments: string[] };

	const readable = $derived(environments.filter(({ id }) => hasPermission('projects:list', id)));
	const projectsQuery = createQuery(() => ({
		...projectListQuery(environmentScope(readable), readable, {
			pagination: { page: 1, limit: -1 },
			sort: { column: 'name', direction: 'asc' },
			filters: { archived: 'all' }
		}),
		enabled: scope === 'specific' && readable.length > 0
	}));

	const saved = $state.snapshot(selected);
	// Projects are matched by path, so agents that use the same path share one option.
	const options = $derived.by(() => {
		const byPath: Record<string, ProjectOption> = {};
		for (const project of projectsQuery.data?.data ?? []) {
			const option = (byPath[project.path] ??= { path: project.path, name: project.name, environments: [] });
			option.environments.push(project.environmentName);
		}
		for (const path of [...saved, ...selected]) byPath[path] ??= { path, name: path, environments: [] };
		return Object.values(byPath);
	});

	function toggle(items: ProjectOption[], checked: boolean) {
		const paths = items.map(({ path }) => path);
		const others = selected.filter((path) => !paths.includes(path));
		selected = checked ? [...others, ...paths].sort() : others;
		error = null;
	}
</script>

<div>
	<Label class="mb-0">{m.project_scope()}</Label>
	<RadioGroup.Root
		class="mt-2"
		value={scope}
		onValueChange={(value) => {
			scope = value as 'all' | 'specific';
			error = null;
		}}
	>
		<div class="grid gap-2">
			<label class="flex cursor-pointer items-start gap-3 rounded-md border border-border/50 p-3 hover:bg-accent/40">
				<RadioGroup.Item value="all" class="mt-0.5" />
				<div class="grid gap-1 leading-none">
					<span class="text-sm font-medium">{m.all_projects()}</span>
					<span class="text-xs text-muted-foreground">{m.all_projects_description()}</span>
				</div>
			</label>
			<label class="flex cursor-pointer items-start gap-3 rounded-md border border-border/50 p-3 hover:bg-accent/40">
				<RadioGroup.Item value="specific" class="mt-0.5" />
				<div class="grid gap-1 leading-none">
					<span class="text-sm font-medium">{m.specific_projects()}</span>
					<span class="text-xs text-muted-foreground">{m.specific_projects_description()}</span>
				</div>
			</label>
		</div>
	</RadioGroup.Root>
	{#if scope === 'specific'}
		<div class="mt-2 space-y-2">
			{#if projectsQuery.error}
				<p class="text-sm text-destructive">{extractApiErrorMessage(projectsQuery.error)}</p>
			{/if}
			{#each projectsQuery.data?.failedEnvironments ?? [] as failure (failure.environment.id)}
				<p class="text-sm text-destructive">{failure.environment.name}: {failure.message}</p>
			{/each}
			{#if projectsQuery.isLoading}
				<Spinner class="mx-auto size-5" />
			{:else}
				<ResourceList
					items={options}
					placeholder={m.search_projects()}
					searchText={(option) => [option.name, option.path, ...option.environments].join(' ')}
					filters={[
						{ value: 'selected', label: m.selected_only(), matches: (option) => selected.includes(option.path) }
					]}
					selected={(option) => selected.includes(option.path)}
					selectable={() => true}
					{toggle}
				>
					{#snippet row(option, id)}
						<Label for={id} class="grid min-w-0 grow cursor-pointer" weight="normal" leading="snug">
							<span class="break-all">{option.name}</span>
							{#if option.environments.length > 0}
								<span class="text-xs break-all text-muted-foreground">
									{option.environments.join(', ')} · {option.path}
								</span>
							{/if}
						</Label>
					{/snippet}
				</ResourceList>
			{/if}
		</div>
	{/if}
	{#if error}
		<p class="mt-1 text-sm text-destructive">{error}</p>
	{/if}
</div>
