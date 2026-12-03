let configured = false;

/**
 * Configures @monaco-editor/react to use our locally installed `monaco-editor`
 * package instead of fetching scripts from cdn.jsdelivr.net so DistSys Studio
 * operates 100% locally and offline.
 */
export async function ensureLocalMonaco(): Promise<void> {
  if (configured || typeof window === 'undefined') {
    return;
  }
  configured = true;

  // Provide minimal fallback worker config so Monaco runs cleanly without external worker URLs.
  const globalWin = window as unknown as {
    MonacoEnvironment?: { getWorker: () => Worker };
  };
  if (!globalWin.MonacoEnvironment) {
    globalWin.MonacoEnvironment = {
      getWorker() {
        const blob = new Blob(['self.onmessage = function() {};'], {
          type: 'text/javascript',
        });
        return new Worker(URL.createObjectURL(blob));
      },
    };
  }

  const [{ loader }, monaco] = await Promise.all([
    import('@monaco-editor/react'),
    import('monaco-editor'),
  ]);
  loader.config({ monaco });
}
