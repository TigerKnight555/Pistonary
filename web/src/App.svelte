<script>
  import { onMount } from 'svelte';
  import { api } from './lib/api.js';
  import { go } from './lib/router.svelte.js';
  import Layout from './components/Layout.svelte';
  import Login from './views/Login.svelte';
  import Garage from './views/Garage.svelte';

  let user = $state(null);
  let loading = $state(true);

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
    go('/garage');
  }

  async function logout() {
    await api.post('/api/auth/logout');
    user = null;
  }
</script>

{#if loading}
  <div class="login"><p class="muted">Pistonary wird geladen …</p></div>
{:else if !user}
  <Login onLogin={loggedIn} />
{:else}
  <Layout {user} onLogout={logout}>
    <Garage />
  </Layout>
{/if}
