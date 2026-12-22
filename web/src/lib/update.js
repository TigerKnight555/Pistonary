// Nach einem angestoßenen Update warten, bis der Server mit einer anderen
// Version antwortet. Während Build und Neustart schlagen Anfragen fehl – erwartet.
export async function waitForVersion(getVersion, oldVersion, {
  interval = 3000,
  timeout = 600000,
  sleep = ms => new Promise(resolve => setTimeout(resolve, ms)),
  now = () => Date.now(),
  timeoutMessage = 'Das Update dauert ungewöhnlich lange und läuft möglicherweise noch. Bitte das Protokoll auf dem Server prüfen (/var/log/pistonary-selfupdate.log).',
} = {}) {
  const end = now() + timeout;
  while (now() < end) {
    await sleep(interval);
    try {
      const v = await getVersion();
      if (v && v !== oldVersion) return v;
    } catch {
      // Server startet gerade neu
    }
  }
  throw new Error(timeoutMessage);
}
