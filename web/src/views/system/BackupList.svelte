<script>
  import { dateTime, fileSize } from '../../lib/backup.js';

  let { files, onrestore, ondelete } = $props();

  function remove(f) {
    if (confirm(`Sicherung vom ${dateTime(f.createdAt)} wirklich löschen?`)) ondelete(f.name);
  }
</script>

<h3>Vorhandene Sicherungen</h3>
{#if !files.length}
  <p class="muted">Noch keine Sicherung.</p>
{:else}
  <ul>
    {#each files as f (f.name)}
      <li>
        <div>
          <div>{dateTime(f.createdAt)}</div>
          <div class="small muted">{fileSize(f.size)}{f.safety ? ' · vor einer Wiederherstellung angelegt' : ''}</div>
        </div>
        <div class="row">
          <a class="btn" href="/api/system/backup/files/{f.name}" download>Herunterladen</a>
          <button type="button" class="btn" onclick={() => onrestore(f.name)}>Wiederherstellen</button>
          <button type="button" class="btn danger" onclick={() => remove(f)}>Löschen</button>
        </div>
      </li>
    {/each}
  </ul>
{/if}

<style>
  ul { list-style: none; margin: 0; padding: 0; }
  li { display: flex; flex-wrap: wrap; justify-content: space-between; align-items: center; gap: 8px; padding: 8px 0; border-top: 1px solid var(--line); }
</style>
