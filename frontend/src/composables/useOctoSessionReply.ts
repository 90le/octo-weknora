import { nextTick, onScopeDispose, ref, watch, type Ref } from 'vue';
import { MessagePlugin } from 'tdesign-vue-next/es/message';
import { sendOctoManualReply, relayMessageToOcto } from '@/api/chat/index';
import type { ChatMessage } from '@/api/chat/streamTypes';

interface OctoReplyResponse {
    success: boolean;
    data?: { message?: ChatMessage; sent_files?: string[]; file_errors?: string[] };
    error?: string;
}

interface Options {
    sessionId: Readonly<Ref<string>>;
    canReply: Readonly<Ref<boolean>>;
    isReplying: Readonly<Ref<boolean>>;
    messagesList: ChatMessage[];
    resolveAssistantMessageId: (message: ChatMessage) => string | undefined;
    isAwaitingInput: (message: ChatMessage) => boolean;
    scrollToBottom: () => void;
}

export function useOctoSessionReply({
    sessionId, canReply, isReplying, messagesList, resolveAssistantMessageId, isAwaitingInput, scrollToBottom,
}: Options) {
    const octoReplyMode = ref('ai');
    const autoRelayToOcto = ref(false);
    const octoManualDraft = ref('');
    const octoManualFiles = ref<File[]>([]);
    const octoFileInputRef = ref<HTMLInputElement | null>(null);
    const sendingOctoManual = ref(false);
    const relayingMsgId = ref('');
    let generation = 0;
    let webTurn: ChatMessage | undefined;
    const scheduled = new Set<ReturnType<typeof setTimeout>>();
    const relays = new Set<string>();

    // A visit is shorter than a session: leaving A and returning to A must
    // invalidate delayed sends as well as replies to already submitted requests.
    const invalidate = () => {
        generation++;
        webTurn = undefined;
        scheduled.forEach(timer => clearTimeout(timer));
        scheduled.clear();
        relays.clear();
        octoReplyMode.value = 'ai';
        autoRelayToOcto.value = false;
        octoManualDraft.value = '';
        octoManualFiles.value = [];
        sendingOctoManual.value = false;
        relayingMsgId.value = '';
    };
    watch([sessionId, canReply], invalidate, { flush: 'sync' });
    onScopeDispose(invalidate);

    const beginOctoWebTurn = (userMessage: ChatMessage) => {
        webTurn = canReply.value ? userMessage : undefined;
    };

    const onOctoManualFilesPicked = (ev: Event) => {
        const input = ev.target as HTMLInputElement;
        const picked = Array.from(input.files || []);
        input.value = '';
        for (const f of picked) {
            if (octoManualFiles.value.length >= 5) {
                MessagePlugin.warning('单次最多添加 5 个附件');
                break;
            }
            if (f.size > 20 * 1024 * 1024) {
                MessagePlugin.warning(`附件「${f.name}」超过 20MB 上限，已跳过`);
                continue;
            }
            octoManualFiles.value.push(f);
        }
    };

    const removeOctoManualFile = (idx: number) => {
        octoManualFiles.value.splice(idx, 1);
    };

    const handleSendOctoManual = async () => {
        if (!canReply.value) return;
        const target = sessionId.value;
        const visit = generation;
        const content = octoManualDraft.value.trim();
        const files = [...octoManualFiles.value];
        if ((!content && !files.length) || sendingOctoManual.value || !sessionId.value) return;
        sendingOctoManual.value = true;
        try {
            const res = await sendOctoManualReply(target, content, true, files) as OctoReplyResponse;
            if (visit !== generation) return;
            if (res?.success && res?.data?.message) {
                messagesList.push({
                    ...res.data.message,
                    role: 'assistant',
                    is_completed: true,
                    channel: 'octo_manual',
                });
                octoManualDraft.value = '';
                octoManualFiles.value = [];
                const fileCount = (res.data.sent_files || []).length;
                const fileNote = fileCount ? `（含 ${fileCount} 个附件）` : '';
                MessagePlugin.success(`已通过原 Bot 发送到 Octo${fileNote}`);
                nextTick(() => { if (visit === generation) scrollToBottom(); });
            } else {
                MessagePlugin.error(res?.error || '发送到 Octo 失败');
            }
        } catch (e) {
            if (visit !== generation) return;
            MessagePlugin.error((e as { response?: { data?: { error?: string } } })?.response?.data?.error || '发送到 Octo 失败，请检查 Bot 渠道状态');
        } finally {
            if (visit === generation) sendingOctoManual.value = false;
        }
    };

    const handleRelayToOcto = async (message: ChatMessage, isAuto = false) => {
        if (!canReply.value || !messagesList.includes(message) || !message.is_completed || message.role !== 'assistant' || isAwaitingInput(message)) return;
        const target = sessionId.value;
        const visit = generation;
        const msgId = resolveAssistantMessageId(message);
        if (!msgId || !sessionId.value || relays.has(msgId)) return;
        if (message.channel === 'octo_relayed' || message.channel === 'octo_manual') return;
        relays.add(msgId);
        relayingMsgId.value = msgId;
        try {
            const res = await relayMessageToOcto(target, msgId, true) as OctoReplyResponse;
            if (visit !== generation) return;
            if (res?.success) {
                message.channel = 'octo_relayed';
                const filesCount = (res?.data?.sent_files || []).length;
                const fileErrs = res?.data?.file_errors || [];
                const fileSummary = filesCount ? `（含 ${filesCount} 个附件）` : '';
                if (fileErrs.length) {
                    MessagePlugin.warning(`正文已发回 Octo${fileSummary}，部分附件未送达：${fileErrs.join('；')}`);
                } else {
                    MessagePlugin.success(isAuto ? `AI 完整回复已自动原路发回 Octo${fileSummary}` : `已发送到原 Octo 会话${fileSummary}`);
                }
            } else {
                MessagePlugin.error(res?.error || '回传到 Octo 失败');
            }
        } catch (e) {
            if (visit !== generation) return;
            MessagePlugin.error((e as { response?: { data?: { error?: string } } })?.response?.data?.error || '回传到 Octo 失败');
        } finally {
            if (visit === generation) {
                relays.delete(msgId);
                if (relayingMsgId.value === msgId) relayingMsgId.value = '';
            }
        }
    };

    // Wait for the entire agent turn, including persisted sandbox artifacts.
    // A failed upload must not relay an older assistant message from the history.
    watch(isReplying, (now, prev) => {
        if (!prev || now) return;
        const anchor = webTurn;
        webTurn = undefined;
        const start = anchor ? messagesList.indexOf(anchor) : -1;
        if (start < 0 || !autoRelayToOcto.value || !canReply.value) return;
        for (let i = messagesList.length - 1; i > start; i--) {
            const message = messagesList[i];
            // A suspended run is not a final response. Do not fall back to an earlier bubble.
            if (message.role === 'assistant' && isAwaitingInput(message)) {
                webTurn = anchor;
                return;
            }
            if (message.role !== 'assistant' || !message.is_completed) continue;
            if (message.channel === 'octo_relayed' || message.channel === 'octo_manual') continue;
            const visit = generation;
            const timer = setTimeout(() => {
                scheduled.delete(timer);
                if (visit === generation && autoRelayToOcto.value) void handleRelayToOcto(message, true);
            }, 400);
            scheduled.add(timer);
            break;
        }
    });

    return {
        octoReplyMode, autoRelayToOcto, octoManualDraft, octoManualFiles, octoFileInputRef,
        sendingOctoManual, relayingMsgId, onOctoManualFilesPicked, removeOctoManualFile,
        handleSendOctoManual, handleRelayToOcto, beginOctoWebTurn,
    };
}
