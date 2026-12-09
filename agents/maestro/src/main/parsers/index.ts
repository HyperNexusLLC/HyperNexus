/**
 * Parser registry barrel.
 *
 * The `./parsers` directory was committed WITHOUT this index (verified
 * 2026-12-08), so `import ... from './parsers'` in process-manager.ts could
 * never resolve. The registry implementation lives in agent-output-parser.ts
 * (registerOutputParser/getOutputParser/hasOutputParser/getAllOutputParsers/
 * clearParserRegistry); claude-output-parser.ts contributes the Claude impl
 * (registration happens in its own module side effects). This barrel is the
 * public surface process-manager re-exports.
 */

export {
  type ParsedEvent,
  type AgentOutputParser,
  type AgentError,
  type AgentErrorType,
  getOutputParser,
  registerOutputParser,
  hasOutputParser,
  getAllOutputParsers,
  clearParserRegistry,
  isValidToolType,
} from './agent-output-parser';

export { ClaudeOutputParser } from './claude-output-parser';
