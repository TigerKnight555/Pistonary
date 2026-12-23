<script>
  import { onMount } from 'svelte';
  import { api, onUnauthorized } from './lib/api.js';
  import { go, route } from './lib/router.svelte.js';
  import { session } from './lib/session.svelte.js';
  import { themeValue } from './lib/theme.js';
  import { loadAutoColors } from './lib/autocolor.svelte.js';
  import Einstellungen from './views/Einstellungen.svelte';
  import PasswordChange from './views/PasswordChange.svelte';
  import Layout from './components/Layout.svelte';
  import Login from './views/Login.svelte';
  import Garage from './views/Garage.svelte';
  import CarPage from './views/CarPage.svelte';
  import Tankbuch from './views/Tankbuch.svelte';
  import Wartung from './views/Wartung.svelte';
  import Kosten from './views/Kosten.svelte';
  import System from './views/System.svelte';
  import Dashboard from './views/Dashboard.svelte';

  const user = $derived(session.user);
  let loading = $state(true);
  const carMatch = $derived(route.path.match(/^\/cars\/(new|\d+)(?:\/([a-z]+))?$/));

  onUnauthorized(() => {
    session.user = null;
  });

  // Design und Farben anwenden (public/theme.js merkt sie sich für den nächsten Start).
  const theme = $derived(session.settings?.theme);
  const custom = $derived(session.settings?.colors ?? null);
  const auto = $derived(!!session.settings?.autoColor && !session.user?.mustChangePassword);
  const carId = $derived(session.settings?.selectedCarId ?? null);
  const customKey = $derived(JSON.stringify(custom));
  $effect(() => {
    if (loading) return; // bis dahin gilt die gemerkte Kopie
    const mode = theme;
    if (!mode) {
      window.pistonaryTheme?.(null);
      return;
    }
    if (!auto) {
      window.pistonaryTheme?.(themeValue(mode, customKey === 'null' ? null : JSON.parse(customKey)));
      return;
    }
    void route.path; // Foto kann inzwischen geändert sein
    loadAutoColors(carId)
      .then(info => info && window.pistonaryTheme?.(themeValue(mode, info.colors)))
      .catch(() => {});
  });

  onMount(async () => {
    try {
      session.user = await api.get('/api/auth/me');
    } catch {
      session.user = null;
    }
    loading = false;
  });

  function loggedIn(u) {
    session.user = u;
    go('/');
  }

  async function logout() {
    try {
      await api.post('/api/auth/logout');
    } finally {
      session.user = null;
    }
  }
</script>

{#if loading}
  <div class="login"><p class="muted">Pistonary wird geladen …</p></div>
{:else if !user}
  <Login onLogin={loggedIn} />
{:else if user.mustChangePassword}
  <PasswordChange onDone={u => (session.user = u)} onLogout={logout} />
{:else}
  <Layout {user} onLogout={logout}>
    {#if carMatch}
      {#key carMatch[1]}<CarPage id={carMatch[1]} tab={carMatch[2]} />{/key}
    {:else if route.path === '/tankbuch' || route.path.startsWith('/tankbuch/')}
      <Tankbuch />
    {:else if route.path === '/wartung' || route.path.startsWith('/wartung/')}
      <Wartung />
    {:else if route.path === '/kosten' || route.path.startsWith('/kosten/')}
      <Kosten />
    {:else if route.path === '/system' && user.isAdmin}
      <System />
    {:else if route.path === '/einstellungen'}
      <Einstellungen onLogout={logout} />
    {:else if route.path === '/garage'}
      <Garage />
    {:else}
      <Dashboard {user} />
    {/if}
  </Layout>
{/if}
