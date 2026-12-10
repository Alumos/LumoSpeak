// 管理员拖动语音成员时放在 dataTransfer 里的类型，值是 LiveKit 身份
export const DRAG_MEMBER = 'application/x-lumo-member';

export const dragsMember = (e: DragEvent) => !!e.dataTransfer?.types.includes(DRAG_MEMBER);
