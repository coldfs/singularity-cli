## 1. Think Before Coding

**Don't assume. Don't hide confusion. Surface tradeoffs.**

Before implementing:
- State your assumptions explicitly. If uncertain, ask.
- If multiple interpretations exist, present them - don't pick silently.
- If a simpler approach exists, say so. Push back when warranted.
- If something is unclear, stop. Name what's confusing. Ask.

## 2. Simplicity First

**Minimum code that solves the problem. Nothing speculative.**

- No features beyond what was asked.
- No abstractions for single-use code.
- No "flexibility" or "configurability" that wasn't requested.
- No error handling for impossible scenarios.
- If you write 200 lines and it could be 50, rewrite it.

Ask yourself: "Would a senior engineer say this is overcomplicated?" If yes, simplify.

## 3. Surgical Changes

**Touch only what you must. Clean up only your own mess.**

When editing existing code:
- Don't "improve" adjacent code, comments, or formatting.
- Don't refactor things that aren't broken.
- Match existing style, even if you'd do it differently.
- If you notice unrelated dead code, mention it - don't delete it.

When your changes create orphans:
- Remove imports/variables/functions that YOUR changes made unused.
- Don't remove pre-existing dead code unless asked.

The test: Every changed line should trace directly to the user's request.

## 4. Goal-Driven Execution

**Define success criteria. Loop until verified.**

Transform tasks into verifiable goals:
- "Add validation" → "Write tests for invalid inputs, then make them pass"
- "Fix the bug" → "Write a test that reproduces it, then make it pass"
- "Refactor X" → "Ensure tests pass before and after"

For multi-step tasks, state a brief plan:
```
1. [Step] → verify: [check]
2. [Step] → verify: [check]
3. [Step] → verify: [check]
```

Strong success criteria let you loop independently. Weak criteria ("make it work") require constant clarification.

## 5. This Repository

**Что это:** singularity-cli — Go-CLI для рабочего окружения (Jira, Mattermost, QA-panel), один бинарник, cobra. Доменные термины — в [CONTEXT.md](CONTEXT.md).

**Структура:**
- `cmd/` — cobra-команды, по файлу на сервис (`jira.go`, `mm.go`, `qa.go`) + `auth.go`/`setup.go` (настройка), `service.go` (общие хелперы), `root.go`
- `internal/jira`, `internal/mm`, `internal/qa` — HTTP-клиенты сервисов и их чистая логика
- `internal/config` — единый конфиг (секции по сервисам, env-переопределения `SINGULARITY_*`)

**Проверка:**
```bash
go test ./...            # тесты НЕ ходят в сеть — внешние API подменяются httptest-фейками
gofmt -l . && go vet ./...   # перед коммитом
```

**Тестовая конвенция (важно):**
- Единый шов: команда целиком через хелпер `runCLI` (аргументы → stdout/stderr/ошибка) против `httptest`-фейка сервиса (`fakeJira`/`fakeMM`/`fakeQA` в `cmd/*_test.go`)
- Каждый тест начинается с `clearServiceEnv(t)` и `t.Setenv("SINGULARITY_CONFIG", <temp>)` — иначе тест утечёт в реальный конфиг или env-переменные разработчика
- Unit-тесты — только у чистых функций без ввода-вывода (конвертеры, форматтеры); новую логику тестируй через шов


## Picking the right models for workflows and subagents

Rankings, higher = better. Cost reflects what I actually pay (OpenAI has really generous
limits), not list price. Intelligence is how hard a problem you can hand the model
unsupervised. Taste covers UI/UX, code quality, API design, and copy.

| model    | cost | intelligence | taste |
|----------|------|--------------|-------|
| sonnet-5 | 5    | 5            | 7     |
| opus-4.8 | 4    | 7            | 8     |
| fable-5  | 2    | 9            | 9     |

How to apply:
- These are defaults, not limits. You have standing permission to override them: if a cheaper
model's output doesn't meet the bar, rerun or redo the work with a smarter model without
asking. Judge the output, not the price tag. Escalating costs less than shipping mediocre
work.
- Cost is a tie-breaker only; when axes conflict for anything that ships, intelligence >
taste > cost.
- Anything user-facing (UI, copy, API design) needs taste ≥ 7.
- Reviews of plans/implementations: fable-5 or opus-4.8, optionally gpt-5.5 as an extra
independent perspective.
- Never use Haiku.
- Claude models (sonnet-5, opus-4.8, fable-5) run via the Agent/Workflow model parameter.
