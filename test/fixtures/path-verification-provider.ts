// Deterministic local provider for runner.test.mjs. Never loaded by the project.
import { createAssistantMessageEventStream, type AssistantMessage } from '@earendil-works/pi-ai';
import type { ExtensionAPI } from '@earendil-works/pi-coding-agent';

export default function (pi: ExtensionAPI) {
  pi.registerProvider('path-fixture', {
    api: 'path-fixture-api', baseUrl: 'http://127.0.0.1/unused', apiKey: 'fixture',
    models: [{ id: 'local', name: 'Local fixture', reasoning: false, input: ['text'],
      cost: { input: 0, output: 0, cacheRead: 0, cacheWrite: 0 }, contextWindow: 8192, maxTokens: 1024 }],
    streamSimple(model, context, options) {
      const stream = createAssistantMessageEventStream();
      queueMicrotask(() => {
        const output: AssistantMessage = { role: 'assistant', content: [], api: model.api,
          provider: model.provider, model: model.id, stopReason: 'pending',
          usage: { input: 0, output: 0, cacheRead: 0, cacheWrite: 0, totalTokens: 0,
            cost: { input: 0, output: 0, cacheRead: 0, cacheWrite: 0, total: 0 } } };
        stream.push({ type: 'start', partial: output });
        const request = context.messages.findLast(m => m.role === 'user' && Array.isArray(m.content) && m.content.some(c => c.type === 'text' && c.text.startsWith('FIXTURE ')));
        const text = request?.content.find(c => c.type === 'text' && c.text.startsWith('FIXTURE '))?.text;
        const steps = JSON.parse((text ?? 'FIXTURE []').slice(8));
        const requestIndex = context.messages.indexOf(request!);
        const completed = context.messages.slice(requestIndex + 1).filter(m => m.role === 'toolResult').length;
        if (steps[completed]) {
          const step = steps[completed];
          const block = { type: 'toolCall' as const, id: `fixture-${completed}`,
            name: step.fixtureWrite ? 'write' : 'path_verification',
            arguments: step.fixtureWrite ? { path: 'src/checked.txt', content: step.fixtureWrite } : step };
          output.content.push(block);
          stream.push({ type: 'toolcall_start', contentIndex: 0, partial: output });
          stream.push({ type: 'toolcall_end', contentIndex: 0, toolCall: block, partial: output });
          output.stopReason = 'toolUse';
        } else {
          const block = { type: 'text' as const, text: 'Fixture complete' };
          output.content.push(block);
          stream.push({ type: 'text_start', contentIndex: 0, partial: output });
          stream.push({ type: 'text_end', contentIndex: 0, content: block.text, partial: output });
          output.stopReason = 'stop';
        }
        if (options?.signal?.aborted) { output.stopReason = 'aborted'; output.errorMessage = 'Aborted'; stream.push({ type: 'error', reason: output.stopReason, error: output }); }
        else stream.push({ type: 'done', reason: output.stopReason, message: output });
        stream.end();
      });
      return stream;
    },
  });
  pi.on('tool_call', event => {
    if (event.toolName === 'bash' && process.env.PV_FIXTURE_BLOCK_BASH === '1') return { block: true, reason: 'Fixture permission denies nested bash' };
  });
}
