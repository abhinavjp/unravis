import path from 'node:path';
import { createInterface } from 'node:readline';
import { pathToFileURL } from 'node:url';
import { collectSnapshot, validateSnapshot } from './collect.mjs';
import { findRoot, parseArgs } from '../lib/cli-util.mjs';

const versions = ['2025-06-18', '2025-03-26', '2024-11-05'];
const tool = {
  name: 'factory_board',
  description: 'Read the current factory board snapshot.',
  inputSchema: { type: 'object', properties: {}, additionalProperties: false },
  annotations: { readOnlyHint: true, destructiveHint: false },
};
const object = (value) => value !== null && typeof value === 'object' && !Array.isArray(value);
const failure = (id, code, message) => ({ jsonrpc: '2.0', id, error: { code, message } });

export function createBoardMcp({ root, collector = collectSnapshot } = {}) {
  return async (request) => {
    if (!object(request) || request.jsonrpc !== '2.0' || typeof request.method !== 'string' ||
        Object.hasOwn(request, 'id') && request.id !== null && typeof request.id !== 'string' &&
        !(typeof request.id === 'number' && Number.isFinite(request.id))) {
      return failure(null, -32600, 'Invalid Request');
    }
    const notification = !Object.hasOwn(request, 'id');
    const id = request.id;
    if (notification) return null;
    if (request.params !== undefined && !object(request.params)) return failure(id, -32602, 'Invalid params');
    let result;
    switch (request.method) {
      case 'initialize':
        if (typeof request.params?.protocolVersion !== 'string') return failure(id, -32602, 'Invalid params');
        result = { protocolVersion: versions.includes(request.params.protocolVersion) ? request.params.protocolVersion : versions[0],
          capabilities: { tools: {} }, serverInfo: { name: 'factory-board', version: '1.0.0' } };
        break;
      case 'tools/list':
        result = { tools: [tool] };
        break;
      case 'tools/call': {
        const params = request.params;
        if (params?.name !== tool.name) return failure(id, -32602, 'Unknown tool');
        if (params.arguments !== undefined && (!object(params.arguments) || Object.keys(params.arguments).length)) {
          return failure(id, -32602, 'Invalid params');
        }
        try {
          const snapshot = await collector({ root });
          if (validateSnapshot(snapshot).length) throw new Error('Invalid snapshot');
          result = { content: [{ type: 'text', text: JSON.stringify(snapshot) }] };
        } catch {
          result = { content: [{ type: 'text', text: 'Snapshot unavailable' }], isError: true };
        }
        break;
      }
      default:
        return failure(id, -32601, 'Method not found');
    }
    return { jsonrpc: '2.0', id, result };
  };
}

export async function main(args = [], { input = process.stdin, output = process.stdout, collector = collectSnapshot } = {}) {
  const { values } = parseArgs(args, {}, [0]);
  const handle = createBoardMcp({ root: findRoot(values.root), collector });
  const lines = createInterface({ input, crlfDelay: Infinity });
  for await (const line of lines) {
    let request;
    try { request = JSON.parse(line); } catch {
      output.write(`${JSON.stringify(failure(null, -32700, 'Parse error'))}\n`);
      continue;
    }
    const response = await handle(request);
    if (response) output.write(`${JSON.stringify(response)}\n`);
  }
}

if (process.argv[1] && import.meta.url === pathToFileURL(path.resolve(process.argv[1])).href) {
  main(process.argv.slice(2)).catch(() => {
    process.stderr.write('board MCP unavailable\n');
    process.exitCode = 2;
  });
}
