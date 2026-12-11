/**
 * 文件下载。
 *
 * 插件 UI 跑在 `sandbox="allow-scripts"` 的 iframe 里，既没有 `allow-popups`
 * 也没有 `allow-downloads`：`<a target="_blank">` 会被拦，`<a download>` 也不会
 * 触发浏览器下载。唯一可靠的落盘通道是宿主的 `fileTransfer.beginSave`
 * （桌面端原生保存对话框，网页端回退为浏览器下载）。
 *
 * 宿主没有该能力时（例如 SDK Dev Host）返回 unsupported，由调用方提示用户
 * 复制链接到浏览器下载，而不是静默失败。
 */

export interface SaveResult {
  saved: boolean;
  /** 宿主不支持保存能力时为 true，调用方应提示用户改用 GitLab 网页。 */
  unsupported: boolean;
}

interface FileTransferHandle {
  handleId: string;
  chunkBytes?: number;
}

interface FileTransferApi {
  beginSave?(options: {
    name: string;
    contentType?: string;
    size?: number;
  }): Promise<FileTransferHandle | null>;
  write?(handleId: string, offset: number, data: string | Uint8Array): Promise<unknown>;
  finish?(handleId: string): Promise<void>;
  cancel?(handleId: string): Promise<void>;
}

function transfer(): FileTransferApi | null {
  const api = (window.dbxPlugin as unknown as { fileTransfer?: FileTransferApi } | undefined)
    ?.fileTransfer;
  return api && typeof api.beginSave === "function" ? api : null;
}

function base64ToBytes(base64: string): Uint8Array<ArrayBuffer> {
  const binary = atob(base64);
  const buffer = new ArrayBuffer(binary.length);
  const bytes = new Uint8Array(buffer);
  for (let index = 0; index < binary.length; index += 1) {
    bytes[index] = binary.charCodeAt(index);
  }
  return bytes;
}

/**
 * 保存 base64 内容为文件。
 * 返回 saved=false 表示用户取消；unsupported=true 表示宿主没有保存能力。
 */
export async function saveBase64File(
  name: string,
  base64: string,
  contentType = "application/octet-stream",
): Promise<SaveResult> {
  const api = transfer();
  if (!api?.beginSave) return { saved: false, unsupported: true };

  const bytes = base64ToBytes(base64);
  const handle = await api.beginSave({ name, contentType, size: bytes.length });
  if (!handle) return { saved: false, unsupported: false };

  try {
    const chunkBytes = handle.chunkBytes && handle.chunkBytes > 0 ? handle.chunkBytes : bytes.length;
    for (let offset = 0; offset < bytes.length; offset += chunkBytes) {
      const slice = bytes.subarray(offset, Math.min(offset + chunkBytes, bytes.length));
      await api.write?.(handle.handleId, offset, slice);
    }
    await api.finish?.(handle.handleId);
    return { saved: true, unsupported: false };
  } catch (error) {
    await api.cancel?.(handle.handleId).catch(() => undefined);
    throw error;
  }
}
