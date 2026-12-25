<script>
  import { onMount, untrack } from 'svelte';
  import { api, onUnauthorized } from './lib/api.js';
  import { go, mayLeave, route } from './lib/router.svelte.js';
  import { session } from './lib/session.svelte.js';
  import { themeValue } from './lib/theme.js';
  import { loadAutoColors } from './lib/autocolor.svelte.js';
  import { offline } from './lib/offline.svelte.js';
  import { undo } from './lib/undo.svelte.js';
  import { createLogout } from './lib/logout.js';
  import { store } from './lib/storage.js';
  import Einstellungen from './views/Einstellungen.svelte';
  import PasswordChange from './views/PasswordChange.svelte';
  import Layout from './components/Layout.svelte';
  import Login from './views/Login.svelte';
  import Garage from './views/Garage.svelte';
  import CarPage from './views/CarPage.svelte';
  import Mappe from './views/Mappe.svelte';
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
    // Abmeldung oder eine gewählte Vorlage überholen das Ergebnis.
    let stale = false;
    loadAutoColors(carId)
      .then(info => info && !stale && window.pistonaryTheme?.(themeValue(mode, info.colors)))
      .catch(() => {});
    return () => (stale = true);
  });

  // Gespeicherte Daten gehören genau einem Benutzer; bei Wechsel oder Abmeldung weg.
  const userKey = $derived(session.user?.id ?? null);
  $effect(() => {
    if (loading) return;
    const id = userKey;
    untrack(() => {
      if (id == null) undo.clear();
      offline.setUser(id == null ? null : session.user);
    });
  });

  const signOut = createLogout(store, () => api.post('/api/auth/logout'));
  const LOGOUT_PENDING = 'Ohne Verbindung abgemeldet. Die Sitzung wird beim Server beendet, sobald er wieder erreichbar ist.';

  async function finishLogout() {
    if (!signOut.pending()) return true;
    const done = await signOut.finish();
    session.notice = done ? '' : LOGOUT_PENDING;
    return done;
  }

  onMount(async () => {
    // Erst die offene Abmeldung, vorher werden keine Benutzerdaten gezeigt.
    if (await finishLogout()) {
      try {
        session.user = await api.get('/api/auth/me');
      } catch {
        session.user = null;
      }
    }
    loading = false;
  });
  onMount(() => {
    window.addEventListener('online', finishLogout);
    return () => window.removeEventListener('online', finishLogout);
  });

  function loggedIn(u) {
    signOut.forget();
    session.notice = '';
    session.user = u;
    go('/');
  }

  async function logout() {
    if (!mayLeave()) return;
    const waiting = offline.queue.length;
    if (waiting && !confirm(`Noch ${waiting === 1 ? 'eine Tankung wartet' : `${waiting} Tankungen warten`} auf die Übertragung. Sie bleiben auf diesem Gerät und werden nach der nächsten Anmeldung gesendet. Trotzdem abmelden?`)) return;
    session.notice = (await signOut.run()) ? '' : LOGOUT_PENDING;
    session.user = null;
  }
</script>

{#if loading}
  <div class="login"><p class="muted">Pistonary wird geladen …</p></div>
{:else if !user}
  <Login onLogin={loggedIn} notice={session.notice} />
{:else if user.mustChangePassword}
  <PasswordChange onDone={u => (session.user = u)} onLogout={logout} />
{:else}
  <Layout {user} onLogout={logout}>
    {#if carMatch?.[2] === 'mappe' && carMatch[1] !== 'new'}
      {#key carMatch[1]}<Mappe id={carMatch[1]} />{/key}
    {:else if carMatch}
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
