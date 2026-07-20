# singularity-cli

Единый CLI для рабочего окружения: задачи **Jira**, треды **Mattermost** и тестовые серверы **QA-panel** — из одного бинарника.

Инструмент рассчитан на двух пользователей сразу: человека в терминале (читаемый вывод по умолчанию) и AI-агента (флаг `--json` даёт стабильный машинный формат, осмысленные exit-коды, никаких зависших интерактивных промптов без TTY).

## Установка

Требуется Go ≥ 1.26.

```bash
# в PATH (кладёт бинарник в ~/go/bin)
go install .

# или просто собрать в текущую директорию
go build -o singularity-cli .
```

## Быстрый старт

```bash
# настроить все сервисы разом (визард спросит URL и токены)
singularity-cli init

# или по одному
singularity-cli auth jira
singularity-cli auth mm
singularity-cli auth qa
```

Настраивать заранее не обязательно: первый вызов команды ненастроенного сервиса в интерактивном терминале сам запустит настройку. Без TTY (скрипт, агент) вместо промпта будет чёткая ошибка с подсказкой.

Проверка:

```bash
singularity-cli jira show PROJ-123
singularity-cli qa status
```

## Команды

### Jira — `singularity-cli jira …`

| Команда | Что делает |
|---|---|
| `show <KEY>` | Показать задачу целиком (описание, кастомные поля, комментарии) как Markdown |
| `state <KEY>` | Краткое состояние: статус, родитель, подзадачи |
| `export <KEY> [--dir <путь>]` | Рекурсивно выгрузить задачу с подзадачами в дерево файлов `TASK.md` |
| `status <KEY> "<Статус>"` | Перевести задачу в статус по имени (при ошибке покажет доступные переходы) |
| `subtask <PARENT> "<Заголовок>" [--desc "<текст>"]` | Создать подзадачу |
| `assign <KEY> --me` | Взять задачу на себя |
| `sprint <PROJECT> [--open]` | Задачи активного спринта проекта (`--open` — только незавершённые) |
| `sprint --board <id> [--open]` | То же в разрезе конкретной доски |

```bash
singularity-cli jira show PROJ-123
singularity-cli jira status PROJ-123 "In Review"
singularity-cli jira subtask PROJ-123 "Написать тесты" --desc "покрыть краевые случаи"
singularity-cli jira sprint PROJ --open
```

### Mattermost — `singularity-cli mm …`

| Команда | Что делает |
|---|---|
| `get <permalink> [-o <файл>]` | Прочитать тред как Markdown (с именами авторов) |
| `get <канал> [-n <N>] [-o <файл>]` | Последние N (default 10) корневых постов канала с пермалинками их тредов |
| `watch <url> [--interval <сек>] [--ignore-author <username>] [--format json\|text] [--history <N>]` | Наблюдать за тредом (пермалинк) или каналом (URL канала) и стримить события |
| `reply <permalink> -m "<текст>"` | Ответить в тред |
| `post <канал> -m "<текст>"` | Опубликовать пост в канал; печатает пермалинк созданного поста |
| `delete <permalink>` | Удалить свой пост (чужой — ошибка ещё до запроса на удаление) |
| `react <permalink> <emoji> [--remove]` | Поставить реакцию на пост (`fire` или `:fire:`); `--remove` снимает свою |

```bash
singularity-cli mm get https://mm.example.com/team/pl/abc123
singularity-cli mm get town-square -n 5     # последние 5 корневых постов канала
singularity-cli mm reply https://mm.example.com/team/pl/abc123 -m "готово"
singularity-cli mm delete https://mm.example.com/team/pl/abc123
singularity-cli mm react https://mm.example.com/team/pl/abc123 :+1:
singularity-cli mm watch https://mm.example.com/team/pl/abc123 --ignore-author mybot
singularity-cli mm post https://mm.example.com/myteam/channels/town-square -m "отчёт готов"
singularity-cli mm post town-square -m "отчёт готов"   # имя канала + team_url из конфига
```

`post` принимает канал двумя способами: полным URL канала или голым именем — тогда сервер и team берутся из `team_url` в конфиге (нет в конфиге — CLI спросит и запомнит; без TTY вернёт ошибку с подсказкой). Напечатанный пермалинк сразу пригоден для `mm get` / `mm watch` / `mm reply`.

`delete` перед удалением сверяет автора поста с текущим пользователем (`/users/me`) — чужой пост не удалит даже админский токен. ⚠️ Удаление корневого поста треда удаляет весь тред (поведение Mattermost).

`watch` по умолчанию пишет line-delimited JSON (по событию на строку) — удобно скармливать агенту через `tail -F`; `--format text` даёт человекочитаемый режим. Типы событий:

- `started` — наблюдение началось (`root_id`, `permalink`, `interval_sec`, `baseline_reply_count`, `ignoring_author`)
- `history` — существующее сообщение треда (`post_id`, `author`, `create_at`, `message`, `is_root`)
- `new_reply` — новый ответ (`post_id`, `author`, `create_at`, `message`, `permalink`)
- `error` — временная ошибка опроса (`detail`), наблюдение продолжается
- `stopped` — корректное завершение по Ctrl-C/SIGTERM (`reason`)

`watch` с каналом (URL `…/channels/<имя>` или голое имя — тогда сервер и team берутся из `team_url` в конфиге, как у `post`) следит за **корневыми постами** канала: реплаи в тредах не эмитятся — за конкретным тредом следит тредовый режим. События аналогичные, но вместо `new_reply` — `new_post`, и в каждом событии есть `channel_id` и `permalink` поста (пригоден для `mm get`/`mm reply`). История при старте по умолчанию не выводится; `--history N` отдаст последние N корневых постов как `history`-события.

```bash
singularity-cli mm watch https://mm.example.com/myteam/channels/town-square --history 20
singularity-cli mm watch town-square --history 1   # имя канала + team_url из конфига
```

`--ignore-author` подавляет `new_reply`/`new_post` для собственных сообщений бота (защита от эха при связке watch + reply/post).

### QA-panel — `singularity-cli qa …`

Управление тестовым сервером. Имя сервера берётся из аргумента, а без него — из `default_server` в конфиге.

| Команда | Что делает |
|---|---|
| `status [server]` | Состояние сервера |
| `start [server]` | Запустить (с локом) |
| `stop [server]` | Остановить |
| `recreate [server]` | Пересоздать с нуля (без сохранения БД) |
| `deploy <project> <branch> [server]` | Задеплоить ветку проекта на сервер |
| `jobs [server]` | Последние джобы деплоя сервера (`-n` — сколько) |
| `projects [запрос]` | Справочник проектов деплоя (фильтр по подстроке) |

`deploy` принимает проект именем или числовым id (см. `projects`), печатает `buildUrl` джобы и выходит; с `--wait` ждёт завершения (опрос каждые 30с, таймаут 30 мин) и возвращает ненулевой код при провале. Флаги `--env` (default `dev`) и `--no-debug` управляют сборкой. Ночью (~23:24 UTC) QA-panel автоматически перекатывает master поверх задеплоенной ветки.

Сессионный токен QA-panel протухает — CLI сам перелогинится по сохранённым кредам и повторит запрос, команды не падают посреди работы.

### Служебные

| Команда | Что делает |
|---|---|
| `auth <jira\|mm\|qa>` | Настроить/перенастроить один сервис |
| `init` | Визард настройки всех сервисов |
| `completion <shell>` | Скрипт автодополнения (bash/zsh/fish/powershell) |

```bash
# автодополнение для zsh
echo 'source <(singularity-cli completion zsh)' >> ~/.zshrc
```

## Машинный вывод (для агентов и скриптов)

У каждой команды с данными есть флаг `--json`:

```bash
singularity-cli --json jira state PROJ-123
# {"key":"PROJ-123","status":"In Progress","parent":"PROJ-100","subtasks":[...]}

singularity-cli --json qa status
# {"server":"y234","id":42,"status":"running","platform_status":"ok"}
```

Исключения: `mm watch` управляется собственным `--format` (JSONL уже по умолчанию), интерактивные `auth`/`init` данных не выводят.

Exit-код: `0` — успех, `1` — ошибка. Ошибки — человекопонятные (в т.ч. 401/403/404 с подсказкой, что чинить).

## Конфигурация

Один файл на все сервисы: `~/.config/singularity-cli/config.json` (права `0600`, создаётся визардом).

```json
{
  "jira": {
    "url": "https://jira.example.com",
    "token": "<personal access token>",
    "fields": {
      "acceptance_criteria": "customfield_10101",
      "steps_to_reproduce": "customfield_10102",
      "actual_result": "customfield_10103",
      "expected_result": "customfield_10104"
    },
    "subtask_issue_type": "Sub-task"
  },
  "mm": {
    "token": "<bot token>",
    "team_url": "https://mm.example.com/myteam"
  },
  "qa": {
    "base_url": "https://qa-panel.example.com/api/v1",
    "username": "user",
    "password": "***",
    "default_server": "y234"
  }
}
```

`jira.fields` и `jira.subtask_issue_type` — необязательные: маппинг кастомных полей для `show` и тип создаваемых подзадач.

Env-переменные перекрывают файл (удобно для CI и одноразовых запусков):

| Переменная | Что перекрывает |
|---|---|
| `SINGULARITY_CONFIG` | путь к конфиг-файлу |
| `SINGULARITY_JIRA_URL`, `SINGULARITY_JIRA_TOKEN` | Jira |
| `SINGULARITY_MM_TOKEN`, `SINGULARITY_MM_TEAM_URL` | Mattermost |
| `SINGULARITY_QA_BASE_URL`, `SINGULARITY_QA_USERNAME`, `SINGULARITY_QA_PASSWORD`, `SINGULARITY_QA_SERVER` | QA-panel |

⚠️ Секреты (токены и пароль QA-panel) хранятся в конфиге открытым текстом — файл защищён правами `0600`, но учитывай это при бэкапах. Это осознанное решение ради неинтерактивной работы агентов (см. `docs/adr/0003`).

## Разработка

```bash
go test ./...          # тесты не ходят в сеть: внешние API подменяются httptest-фейками
go vet ./... && gofmt -l .
```

Архитектурные решения — в [docs/adr/](docs/adr/), доменный словарь — в [CONTEXT.md](CONTEXT.md).
