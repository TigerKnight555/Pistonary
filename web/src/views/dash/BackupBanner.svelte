<script>
  import { onMount } from 'svelte';
  import { api } from '../../lib/api.js';
  import { backupWarning } from '../../lib/backup.js';

  let warning = $state('');

  onMount(async () => {
    try {
      warning = backupWarning(await api.get('/api/system/backup'));
    } catch {
      // Der Hinweis ist Beiwerk; Fehler zeigt die System-Seite.
    }
  });
</script>

{#if warning}
  <div class="banner" role="alert" style="margin-bottom:18px">{warning} <a href="#/system">Zur Sicherung</a></div>
{/if}
