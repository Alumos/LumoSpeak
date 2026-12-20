import { toast } from 'svelte-sonner';
import { errorText } from '#lib/api/client.js';

/** 操作失败时弹出提示：接口错误显示服务器的说明，否则显示 fallback。 */
export const fail = (e: unknown, fallback: string) => void toast.error(errorText(e, fallback));
