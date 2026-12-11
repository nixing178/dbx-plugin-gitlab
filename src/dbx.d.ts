export {};

declare global {
  interface DbxPluginContext {
    connectionId?: string;
    connectionName?: string;
    databaseType?: string;
    [key: string]: unknown;
  }

  interface DbxPluginTheme {
    appearance: "light" | "dark";
    tokens?: Record<string, string>;
  }

  interface DbxPluginStorage {
    get(key: string): Promise<unknown>;
    set(key: string, value: unknown): Promise<void>;
  }

  interface DbxPlugin {
    ready: Promise<void>;
    storage?: DbxPluginStorage;
    context: DbxPluginContext;
    locale: string;
    theme: DbxPluginTheme;
    capabilities: Record<string, boolean>;
    invoke<T = unknown>(
      method: string,
      params?: Record<string, unknown>,
      options?: { timeoutMs?: number },
    ): Promise<T>;
    onEvent?(fn: (event: { method: string; params: unknown }) => void): () => void;
    copy?(text: string): Promise<void> | void;
    openUrl?(url: string): Promise<{ opened: boolean }>;
    fileTransfer?: {
      beginSave?(options: {
        name: string;
        contentType?: string;
        size?: number;
      }): Promise<{ handleId: string; chunkBytes?: number } | null>;
      write?(handleId: string, offset: number, data: string | Uint8Array): Promise<unknown>;
      finish?(handleId: string): Promise<void>;
      cancel?(handleId: string): Promise<void>;
    };
  }

  interface Window {
    dbxPlugin?: DbxPlugin;
  }
}
