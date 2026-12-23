<script>
  import { onMount } from 'svelte';
  import { api, onUnauthorized } from './lib/api.js';
  import { go, route } from './lib/router.svelte.js';
  import Layout from './components/Layout.svelte';
  import Login from './views/Login.svelte';
  import Garage from './views/Garage.svelte';
  import CarPage from './views/CarPage.svelte';
  import Tankbuch from './views/Tankbuch.svelte';
  import Wartung from './views/Wartung.svelte';
  import Kosten from './views/Kosten.svelte';
  import System from './views/System.svelte';
  import Dashboard from './views/Dashboard.svelte';

  let user = $state(null);
  let loading = $state(true);
  const carMatch = $derived(route.path.match(/^\/cars\/(new|\d+)(?:\/([a-z]+))?$/));

  onUnauthorized(() => {
    user = null;
  });

  onMount(async () => {
    try {
      user = await api.get('/api/auth/me');
    } catch {
      user = null;
    }
    loading = false;
  });

  function loggedIn(u) {
    user = u;
    go('/');
  }

  async function logout() {
    try {
      await api.post('/api/auth/logout');
    } finally {
      user = null;
    }
  }
</script>

{#if loading}
  <div class="login"><p class="muted">Pistonary wird geladen …</p></div>
{:else if !user}
  <Login onLogin={loggedIn} />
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
    {:else if route.path === '/garage'}
      <Garage />
    {:else}
      <Dashboard {user} />
    {/if}
  </Layout>
{/if}
