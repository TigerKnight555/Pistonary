<script>
  // Offline braucht einen Service Worker und damit HTTPS oder localhost.
  const available = window.isSecureContext && 'serviceWorker' in navigator;
</script>

<section class="card">
  <header><h2>Handy-App &amp; Offline</h2></header>
  {#if available}
    <p><span class="chip ok">Offline verfügbar</span></p>
    <p class="small muted">Nach dem ersten Öffnen startet Pistonary auch ohne Netz und zeigt die zuletzt gesehenen Daten. Neue Tankungen kannst du unterwegs erfassen, sie werden später übertragen.</p>
  {:else}
    <p><span class="chip soon">Offline nicht verfügbar</span></p>
    <p class="small muted">Browser erlauben das nur über HTTPS oder auf localhost. Über eine Adresse wie http://192.168.… braucht Pistonary immer eine Verbindung. Mit einem Reverse-Proxy und Zertifikat (HTTPS) wird die Funktion frei.</p>
  {/if}
  <p class="small"><strong>Zum Startbildschirm hinzufügen:</strong></p>
  <ul class="small muted">
    <li>iPhone und iPad (Safari): Teilen, dann „Zum Home-Bildschirm“.</li>
    <li>Android (Chrome): Menü, dann „App installieren“ oder „Zum Startbildschirm hinzufügen“.</li>
    <li>PC (Chrome, Edge): Symbol „Installieren“ in der Adresszeile.</li>
  </ul>
</section>
