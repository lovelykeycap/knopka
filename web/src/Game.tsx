import { useEffect, useLayoutEffect, useState, type FormEvent } from 'react'
import {
  ArrowRight,
  Check,
  ChevronRight,
  CircleCheck,
  CircleX,
  Pause,
  Play,
  SendHorizontal,
  Trophy,
  Undo2,
  X,
  Zap,
} from 'lucide-react'
import { identify, type RoomProps, type Question } from './types'
import { Avatar, score } from './ui'
import { Content } from './Media'
import { Clock } from './Clock'
import { BuzzFrame } from './Reading'
import { preventBuzzClick } from './buzzer'
import { AnswerOptions, Recommendation } from './Answer'
import './answer.css'

const names: Record<string, string> = {
  stake: 'Аукцион',
  stakeAll: 'Тайные ставки',
  secret: 'Кот в мешке',
  secretPublicPrice: 'Кот в мешке',
  secretNoQuestion: 'Подарок',
  noRisk: 'Без риска',
  forAll: 'Для всех',
  forYourself: 'Свой вопрос',
}

type Props = RoomProps & { people: () => void }
export function Game(props: Props) {
  const { state, send, people, connected } = props
  const { can, host, contestants, chooser, active } = identify(state)
  const { phase, question: q, paused } = state
  useEffect(() => {
    window.scrollTo(0, 0)
  }, [state.round, q?.part, !!q, phase === 'reveal'])
  if (phase === 'finished') {
    const results = contestants.filter((p) => !p.waiting).sort((a, b) => b.score - a.score)
    return (
      <main className="panel results">
        <Trophy size={48} />
        <h1>Итоги игры</h1>
        <p>{state.package.name}</p>
        {results.map((p) => (
          <div key={p.id} className="row">
            <strong>{results.findIndex((v) => v.score === p.score) + 1}</strong>
            <Avatar name={p.name} />
            <b className="grow">{p.name}</b>
            <strong>{score(p.score)}</strong>
          </div>
        ))}
        {host && (
          <button className="primary big" onClick={() => send('reset')}>
            В комнату ожидания
            <ArrowRight />
          </button>
        )}
      </main>
    )
  }
  const focus = q?.active || (!q || phase === 'give' ? chooser?.id : '')
  return (
    <main className="game">
      {phase === 'buzz' && <BuzzFrame state={state} offset={props.offset} />}
      <div className="game-head spread">
        <h1>{state.roundName || 'Раунд ' + (state.round + 1)}</h1>
        <span>
          {state.round + 1} из {state.package.rounds}
        </span>
      </div>
      <div className="scores">
        {contestants.map((p) => (
          <button
            key={p.id}
            className={(focus === p.id ? 'focus ' : '') + (p.id === state.me ? 'self' : '')}
            onClick={people}
            title={p.name}
          >
            <Avatar name={p.name} />
            <div>
              <small>
                {p.name}
                {p.id === state.me ? ' (вы)' : ''}
              </small>
              <b>{score(p.score)}</b>
            </div>
            {!p.online ? (
              <i>Нет связи</i>
            ) : p.correct !== undefined ? (
              p.correct ? (
                <CircleCheck className="yes" />
              ) : (
                <CircleX className="no" />
              )
            ) : p.ready ? (
              <Check />
            ) : p.id === active?.id && phase === 'answer' ? (
              <Zap fill="currentColor" />
            ) : null}
          </button>
        ))}
      </div>
      {q ? <QuestionView key={q.id} {...props} question={q} /> : <Board {...props} />}
      {paused && (
        <div className="pause">
          <Pause size={40} />
          <h1>Пауза</h1>
          {can('resume') ? (
            <button className="primary" disabled={!connected} onClick={() => send('resume')}>
              <Play />
              Продолжить
            </button>
          ) : (
            <p>Игра продолжится по команде ведущего</p>
          )}
        </div>
      )}
    </main>
  )
}

function Board({ state, send, connected }: RoomProps) {
  const { can, chooser } = identify(state)
  const eliminate = state.phase === 'eliminate'
  const myTurn = chooser?.id === state.me
  const board = state.board || []
  return (
    <>
      <div className="whose-turn" aria-live="polite">
        {myTurn
          ? eliminate
            ? 'Уберите одну тему'
            : 'Ваш ход! Выберите вопрос'
          : chooser
            ? chooser.name + (eliminate ? ' убирает тему' : ' выбирает вопрос')
            : 'Ждём игроков'}
      </div>
      {eliminate ? (
        <div className="eliminate">
          {board.map((theme, i) => (
            <button
              key={i}
              className={theme.eliminated ? 'out' : ''}
              disabled={!connected || !can('eliminate') || theme.eliminated}
              onClick={() => send('eliminate', { theme: i })}
            >
              {theme.name}
              <X />
            </button>
          ))}
        </div>
      ) : (
        <div className="board">
          {board.map((theme, i) => (
            <div className="board-row" key={i}>
              <div title={theme.comments}>{theme.name}</div>
              <div
                className="cells"
                style={
                  {
                    '--cells': Math.min(7, theme.cells?.length || 1),
                    '--small-cells': Math.min(6, theme.cells?.length || 1),
                  } as React.CSSProperties
                }
              >
                {theme.cells?.map(({ price, used }, j) => (
                  <button
                    key={j}
                    className={used || price < 0 ? 'used' : price >= 10000 ? 'big-price' : ''}
                    aria-label={theme.name + ' за ' + price}
                    disabled={!connected || !can('pick') || used || price < 0}
                    onClick={() => send('pick', { theme: i, question: j })}
                  >
                    {used || price < 0 ? '' : score(price)}
                  </button>
                ))}
              </div>
            </div>
          ))}
        </div>
      )}
    </>
  )
}

function QuestionView(props: RoomProps & { question: Question }) {
  const { question: q, state, offset, code, sound, send } = props
  const { active, host, contestants, chooser, me, can, showBuzzer } = identify(state)
  const { phase, paused } = state
  const reveal = phase === 'reveal'
  const judge = phase === 'answer' || phase === 'judge'
  const joint = phase === 'write' || phase === 'bet'
  const readingFinished = state.settings.autoOpen && state.settings.falseStarts === 'all' && phase !== 'read'
  const stopQuestion =
    readingFinished ||
    phase === 'judge' ||
    (phase === 'answer' &&
      (q.type === 'simple' ||
        active?.ready ||
        (!!(q.answerDuration || state.settings.answerTime) && !state.deadline)))
  const media = { code, paused, sound }
  const mapAccess = useState<string>()
  const playing = contestants.filter((p) => p.eligible)
  const right = q.right?.join(' / ')
  const noContent = !q.content?.length
  const pointImage =
    q.answerType === 'point'
      ? q.content?.filter((it) => it.type === 'image' && it.placement !== 'replic').at(-1)
      : undefined
  const targetAnswer = q.answerType === 'point' && q.target && pointImage
  const hasMedia =
    (reveal && targetAnswer) ||
    (reveal ? q.answer : q.content)?.some(
      (item) => item.url && ['image', 'video', 'audio'].includes(item.type),
    )
  const number = q.answerType === 'number'
  return (
    <div className={'question-view ' + (showBuzzer ? 'can-buzz' : '')}>
      <section className={'stage' + (reveal ? ' revealed' : '') + (hasMedia ? ' media-stage' : '')}>
        <div className="stage-head">
          <b>
            {q.theme || names[q.type]}
            {q.price > 0 ? ' · ' + score(q.price) : ''}
          </b>
          {q.parts > 1 && q.part > 0 && (
            <span>
              {q.part} / {q.parts}
            </span>
          )}
          <Clock state={state} offset={offset} />
        </div>
        <div className="stage-body" aria-live="polite">
          {reveal ? (
            <>
              <b className="answer-label">Правильный ответ</b>
              {right && <div className="prompt">{right}</div>}
              {number && !!q.answerDeviation && <span>Допуск ±{q.answerDeviation}</span>}
              {targetAnswer && (
                <Content
                  {...media}
                  items={[pointImage]}
                  mapImage={pointImage}
                  mapAccess={mapAccess}
                  room={props}
                />
              )}
              <Content key={'r' + q.part} {...media} items={q.answer} room={props} />
              {!right && !targetAnswer && !q.answer?.length && (
                <div>
                  {q.type === 'secretNoQuestion'
                    ? active?.correct
                      ? 'Бонус начислен'
                      : 'Подарок пропущен'
                    : 'Ответ не указан в паке'}
                </div>
              )}
              {q.comments && <p className="explanation">{q.comments}</p>}
            </>
          ) : (
            <>
              {q.context && <p className="context-line">{q.context}</p>}
              {names[q.type] && <b className="kind">{names[q.type]}</b>}
              {phase === 'give' ? (
                <>
                  <p className="prompt">
                    {me.id === state.chooser
                      ? 'Кому передадите вопрос?'
                      : (chooser?.name || 'Ведущий') + ' выбирает игрока'}
                  </p>
                  {q.max > 0 && (
                    <b>
                      {q.min} – {q.max}
                    </b>
                  )}
                </>
              ) : phase === 'price' || phase === 'bid' ? (
                <p className="prompt">
                  {active?.id === me.id
                    ? phase === 'bid'
                      ? 'Ваша ставка?'
                      : 'Выберите цену'
                    : (active?.name || 'Ведущий') + (phase === 'bid' ? ' делает ставку' : ' выбирает цену')}
                </p>
              ) : phase === 'bet' ? (
                <p className="prompt">
                  {can('bet')
                    ? 'Сделайте ставку'
                    : me.ready
                      ? 'Ставка принята · ' + me.bet
                      : 'Игроки делают ставки'}
                </p>
              ) : noContent ? (
                <p className="prompt">Слушайте ведущего</p>
              ) : (
                <Content
                  key={q.part}
                  items={q.content}
                  {...media}
                  paused={paused || stopQuestion}
                  room={props}
                  mapImage={pointImage}
                  mapAccess={mapAccess}
                />
              )}
              <AnswerOptions {...props} />
              {phase === 'bid' && q.leader && (
                <b>
                  {identify(state).find(q.leader)?.name} · {q.allIn ? 'Ва-банк · ' : ''}
                  {score(q.price)}
                </b>
              )}
              {joint && (
                <span>
                  Готовы {playing.filter((p) => p.ready).length} из {playing.length}
                </span>
              )}
            </>
          )}
        </div>
        {judge && (
          <div className="answering" role="status">
            {me.id === active?.id
              ? 'Вы отвечаете'
              : (phase === 'judge' ? 'Ответ игрока · ' : 'Отвечает ') + active?.name}
            {host && <Recommendation player={active} />}
            {active?.answer ? (
              <strong>{active.answer}</strong>
            ) : phase === 'judge' && host ? (
              <strong>Ответ не получен</strong>
            ) : null}
            {phase === 'answer' &&
              !active?.ready &&
              !state.deadline &&
              (state.settings.answerTime > 0 || (q.type !== 'simple' && !!q.answerDuration)) &&
              !paused &&
              ' · Время вышло'}
          </div>
        )}
        {phase === 'buzz' && !showBuzzer && (
          <div className="answering">
            {me.waiting
              ? state.final
                ? 'Финал уже начался'
                : 'Вы в игре со следующего вопроса'
              : me.tried
                ? 'Вы уже отвечали'
                : 'Кнопка открыта'}
          </div>
        )}
        {phase === 'read' && !hasMedia && !showBuzzer && (
          <div className="answering">
            {state.readingDuration || q.content?.some((item) => item.type === 'text')
              ? 'Читаем вопрос'
              : 'Показ задания'}
          </div>
        )}
      </section>
      {reveal && contestants.some((p) => p.answer || p.bet != null) && (
        <div className="panel submissions">
          {contestants
            .filter((p) => p.answer || p.bet != null)
            .map((p) => (
              <div key={p.id} className="row">
                <b>{p.name}</b>
                <span className="grow">{p.answer || 'Нет ответа'}</span>
                <b>{p.bet}</b>
                {p.correct ? (
                  <CircleCheck className="yes" />
                ) : p.correct === false ? (
                  <CircleX className="no" />
                ) : null}
              </div>
            ))}
        </div>
      )}
      {host &&
        !reveal &&
        (right || q.target || q.showmanComments || q.wrong?.length || q.comments || q.keyContent?.length) && (
          <details className="host-note" key={phase + String(!!right)} open={judge}>
            <summary>Подсказка для ведущего</summary>
            {right && <b>{right}</b>}
            {q.keyContent && <Content {...media} items={q.keyContent} manual />}
            {number && !!q.answerDeviation && <span> · Допуск ±{q.answerDeviation}</span>}
            {targetAnswer && <p>Верная область отмечена зелёным на картинке.</p>}
            {q.wrong?.length ? <div>Не засчитывать — {q.wrong.join(', ')}</div> : null}
            {q.showmanComments && <p>{q.showmanComments}</p>}
            {q.comments && <p>{q.comments}</p>}
          </details>
        )}
      <Controls key={showBuzzer ? 'buzzer' : state.phaseId} {...props} question={q} />
      {reveal && q.content?.length ? (
        <details className="host-note">
          <summary>Посмотреть вопрос</summary>
          {q.context && <p>{q.context}</p>}
          <Content items={q.content} {...media} manual />
        </details>
      ) : null}
      {can('undo') && (
        <button className="plain undo" onClick={() => send('undo')}>
          <Undo2 size={18} />
          Отменить оценку
        </button>
      )}
    </div>
  )
}

function Controls({ question: q, state, send, connected }: RoomProps & { question: Question }) {
  const { can, me, contestants, active, host, showBuzzer, buzzAction } = identify(state)
  const { phase } = state
  const judging = can('correct')
  const number = q.answerType === 'number'
  const custom =
    (q.answerType === 'select' && !!q.answerOptions?.length) ||
    (q.answerType === 'point' && q.content?.some((it) => it.type === 'image'))
  const betting = can('bid') || can('price') || can('bet')
  const [reply, setReply] = useState('')
  const [amount, setAmount] = useState(String(q.min))
  if (state.paused) return null
  function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const text = reply.trim()
    const input = e.currentTarget.querySelector('input')!
    input.setCustomValidity(text ? '' : 'Введите ответ')
    if (input.reportValidity()) send('submit', { text })
  }
  return (
    <div className="controls">
      {can('give') && (
        <div className="choices">
          {contestants
            .filter((p) => p.eligible)
            .map((p) => (
              <button key={p.id} className="secondary" onClick={() => send('give', { player: p.id })}>
                <Avatar name={p.name} />
                {p.name}
              </button>
            ))}
        </div>
      )}
      {(betting || can('pass') || can('allIn')) && (
        <div className="bets">
          {host && active && active.id !== me.id && <small>Выбор за игрока · {active.name}</small>}
          {betting && (
            <form
              className="row"
              onSubmit={(e) => {
                e.preventDefault()
                send(phase, { amount: Number(new FormData(e.currentTarget).get('amount')) })
              }}
            >
              <label>
                {q.min === q.max ? score(q.min) : q.min + ' – ' + q.max}
                {q.step > 1 && ' · шаг ' + q.step}
                <input
                  type="number"
                  inputMode="numeric"
                  name="amount"
                  min={q.min}
                  max={q.max}
                  step={q.step || 1}
                  value={amount}
                  onChange={(e) => setAmount(e.currentTarget.value)}
                  required
                />
              </label>
              <button className="primary">
                {phase === 'price' ? 'Выбрать' : 'Поставить'}
                <Check />
              </button>
            </form>
          )}
          <div className="row">
            {can('allIn') && (
              <button className="secondary grow" onClick={() => send('allIn')}>
                Ва-банк
              </button>
            )}
            {can('pass') && (
              <button className="secondary grow" onClick={() => send('pass')}>
                Пас
              </button>
            )}
          </div>
        </div>
      )}
      {can('submit') && !custom && (
        <form className="reply row" onSubmit={submit}>
          <input
            value={reply}
            onChange={(e) => {
              e.currentTarget.setCustomValidity('')
              setReply(Array.from(e.currentTarget.value).slice(0, 500).join(''))
            }}
            required
            name="reply"
            inputMode={number ? 'decimal' : 'text'}
            pattern={number ? '\\s*[+\\-]?(?:[0-9]+(?:[.,][0-9]*)?|[.,][0-9]+)\\s*' : undefined}
            title={number ? 'Введите число' : undefined}
            autoComplete="off"
            placeholder={
              number ? 'Введите число' : phase === 'write' ? 'Напишите ответ' : 'Ответьте вслух или напишите'
            }
            aria-label="Ваш ответ"
          />
          <button className="primary square" aria-label="Отправить ответ">
            <SendHorizontal />
          </button>
        </form>
      )}
      {phase === 'write' && me.ready && <b className="waiting">Ответ принят · {me.answer}</b>}
      {showBuzzer && !!me.falseStartUntil && (
        <span className="toast" role="status">
          Фальстарт
        </span>
      )}
      {showBuzzer && <Buzzer send={send} action={connected ? buzzAction : undefined} />}
      {can('check') && (
        <button className="secondary" onClick={() => send('check')}>
          Сверить с ответом пака
        </button>
      )}
      {judging && (
        <div className="row">
          <button className="danger grow" onClick={() => send('wrong')}>
            <X />
            Неверно
          </button>
          <button className="success grow" onClick={() => send('correct')}>
            <Check />
            Верно
          </button>
        </div>
      )}
      {can('retry') && (
        <button className="plain" onClick={() => send('retry')}>
          Сбросить нажатие
        </button>
      )}
      {can('close') && (
        <button className="secondary" onClick={() => send('close')}>
          {phase === 'write' ? 'Закончить приём ответов' : 'Закончить приём ставок'}
        </button>
      )}
      {/* Keep the playing host's sticky controls the same height as the frame opens. */}
      {(can('open') || (host && showBuzzer && phase === 'buzz')) && (
        <button
          className={state.settings.autoOpen ? 'secondary' : 'primary big'}
          disabled={!can('open')}
          onClick={() => send('open')}
        >
          {state.settings.autoOpen ? 'Пропустить чтение' : 'Разрешить ответы'}
          <Zap />
        </button>
      )}
      {can('next') && (
        <button
          className={state.settings.autoOpen ? 'secondary' : 'primary big'}
          onClick={() => send('next')}
        >
          {q.part < q.parts && state.settings.autoOpen ? 'Пропустить фрагмент' : 'Дальше'}
          <ArrowRight />
        </button>
      )}
      {can('reveal') && (
        <button className="plain" onClick={() => send('reveal')}>
          Показать ответ
          <ChevronRight size={18} />
        </button>
      )}
    </div>
  )
}

function Buzzer({ send, action }: Pick<RoomProps, 'send'> & { action?: 'falseStart' | 'buzz' }) {
  // Switch the shortcut in the same commit that draws the frame.
  useLayoutEffect(() => {
    function key(e: KeyboardEvent) {
      if (
        e.defaultPrevented ||
        e.code !== 'Space' ||
        e.altKey ||
        e.ctrlKey ||
        e.metaKey ||
        document.querySelector('dialog[open],.activity:not([hidden])') ||
        (e.target as HTMLElement)?.closest(
          'input,textarea,select,button:not(.buzz-control),audio,video,summary,[contenteditable]',
        )
      )
        return
      e.preventDefault()
      if (action && !e.repeat) send(action)
    }
    window.addEventListener('keydown', key)
    return () => window.removeEventListener('keydown', key)
  }, [send, action])
  return (
    <button
      className="buzz-control"
      ref={preventBuzzClick}
      disabled={!action}
      onKeyDown={(e) => {
        if (e.key === 'Enter' && e.repeat) e.preventDefault()
      }}
      onPointerDown={(e) => {
        if (action && e.isPrimary && e.button === 0) send(action)
      }}
      onClick={(e) => {
        if (action && e.detail === 0) send(action)
      }}
    >
      <Zap fill="currentColor" />
      Ответить
      <kbd aria-hidden="true">Пробел</kbd>
    </button>
  )
}
