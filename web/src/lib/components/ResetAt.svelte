<!-- When a daily limit starts again: the next 00:00 UTC, in the reader's own time ("01:00"), with UTC on hover. -->
<script lang="ts">
  let { at = null }: { at?: string | null } = $props();
  const next = () => { const d = new Date(); return new Date(Date.UTC(d.getUTCFullYear(), d.getUTCMonth(), d.getUTCDate() + 1)); };
  const when = $derived(at ? new Date(at) : next());
  const local = $derived(when.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', hourCycle: 'h23' }));
  const utc = $derived(`${String(when.getUTCHours()).padStart(2, '0')}:${String(when.getUTCMinutes()).padStart(2, '0')} UTC`);
</script>

<time datetime={when.toISOString()} title={utc}>{local}</time>
