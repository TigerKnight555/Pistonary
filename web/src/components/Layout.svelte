<script>
  import { route, go } from '../lib/router.svelte.js';
  import { ICON, LOGO } from '../lib/icons.js';
  import QuickHost from './QuickHost.svelte';
  import OfflineBar from './OfflineBar.svelte';
  import UndoToast from './UndoToast.svelte';

  let { user, onLogout, children } = $props();

  // wide: auf schmalen Bildschirmen über „Einstellungen“ erreichbar (kein Platz).
  const nav = $derived([
    { path: '/dashboard', label: 'Dashboard', icon: ICON.dash, also: [] },
    { path: '/garage', label: 'Garage', icon: ICON.garage, also: ['/cars'] },
    { path: '/wartung', label: 'Wartung', icon: ICON.maint, also: [] },
    { path: '/tankbuch', label: 'Tankbuch', icon: ICON.manage, also: [] },
    { path: '/kosten', label: 'Kosten', icon: ICON.costs, also: [] },
    { path: '/einstellungen', label: 'Einstellungen', icon: ICON.settings, also: [] },
    ...(user.isAdmin ? [{ path: '/system', label: 'System', icon: ICON.system, also: [], wide: true }] : []),
  ]);

  const section = $derived('/' + (route.path.split('/')[1] || 'dashboard'));
  const isCurrent = item => section === item.path || item.also.includes(section);
</script>

<div class="shell">
  <nav class="nav" aria-label="Hauptnavigation">
    <div class="brandmark">{@html LOGO}Pistonary</div>
    {#each nav as item (item.path)}
      <button class:wide={item.wide} onclick={() => go(item.path)} aria-current={isCurrent(item) ? 'page' : undefined}>
        {@html item.icon}<span>{item.label}</span>
      </button>
    {/each}
    <div class="spacer"></div>
    <div class="who">
      Angemeldet als <strong>{user.name}</strong><br>
      <button class="btn ghost small" style="padding:4px 0;min-height:0" onclick={onLogout}>Abmelden</button>
    </div>
  </nav>
  <main class="main"><div class="wrap"><OfflineBar />{@render children()}</div></main>
  <QuickHost />
  <UndoToast />
</div>
