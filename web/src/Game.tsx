import { useEffect, useState, type FormEvent } from 'react'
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
import { Clock, useSeconds } from './Clock'
import { BuzzFrame } from './Reading'
import { preventBuzzClick } from './buzzer'
import { AnswerOptions, TargetImage, Recommendation } from './Answer'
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
    const results = [...contestants].sort((a, b) => b.score - a.score)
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
      {q ? <QuestionView {...props} question={q} /> : <Board {...props} />}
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
  const { active, host, contestants, chooser, me, can } = identify(state)
  const { phase, paused } = state
  const reveal = phase === 'reveal'
  const judge = phase === 'answer' || phase === 'judge'
  const joint = phase === 'write' || phase === 'bet'
  const media = { code, paused: paused || (judge && q.type === 'simple'), sound }
  const playing = contestants.filter((p) => p.eligible)
  const right = q.right?.join(' / ')
  const showBuzzer =
    can('buzz') || can('falseStart') || (!!me.falseStartUntil && (phase === 'read' || phase === 'buzz'))
  const noContent = !q.content?.length
  const pointImage = q.content?.find((it) => it.type === 'image')
  const targetAnswer = q.answerType === 'point' && q.target && pointImage
  const number = q.answerType === 'number'
  return (
    <div className={'question-view ' + (showBuzzer ? 'can-buzz' : '')}>
      <section className={'stage ' + (reveal ? 'revealed' : '')}>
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
                <TargetImage
                  src={'/api/rooms/' + code + '/media/' + encodeURIComponent(pointImage.url!)}
                  room={props}
                />
              )}
              <Content key={'r' + q.part} {...media} items={q.answer} room={props} />
              {!right && !targetAnswer && !q.answer?.length && (
                <div>{q.type === 'secretNoQuestion' ? 'Бонус начислен' : 'Ответ не указан в паке'}</div>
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
                <Content key={q.part} items={q.content} {...media} room={props} />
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
          <div className="answering">{me.tried ? 'Вы уже отвечали' : 'Кнопка открыта'}</div>
        )}
        {phase === 'read' && (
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
      {host && !reveal && (right || q.target || q.showmanComments || q.wrong?.length || q.comments) && (
        <details className="host-note" key={phase + String(!!right)} open={judge}>
          <summary>Подсказка для ведущего</summary>
          {right && <b>{right}</b>}
          {number && !!q.answerDeviation && <span> · Допуск ±{q.answerDeviation}</span>}
          {targetAnswer && <p>Верная область отмечена зелёным на картинке.</p>}
          {q.wrong?.length ? <div>Не засчитывать — {q.wrong.join(', ')}</div> : null}
          {q.showmanComments && <p>{q.showmanComments}</p>}
          {q.comments && <p>{q.comments}</p>}
        </details>
      )}
      {!paused && <Controls {...props} question={q} />}
      {reveal && q.content?.length ? (
        <details className="host-note">
          <summary>Посмотреть вопрос</summary>
          <Content items={q.content} {...media} paused />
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

function Controls({ question: q, state, send, connected, offset }: RoomProps & { question: Question }) {
  const { can, me, contestants, active, host } = identify(state)
  const { phase } = state
  const judging = can('correct')
  const number = q.answerType === 'number'
  const custom =
    (q.answerType === 'select' && !!q.answerOptions?.length) ||
    (q.answerType === 'point' && q.content?.some((it) => it.type === 'image'))
  const betting = can('bid') || can('price') || can('bet')
  function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const text = String(new FormData(e.currentTarget).get('reply')).trim()
    if (text) send('submit', { text })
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
        <div className="bets" key={state.turn}>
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
                  defaultValue={q.min}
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
            maxLength={500}
            required
            name="reply"
            inputMode={number ? 'decimal' : 'text'}
            pattern={number ? '[+\\-]?(?:[0-9]+(?:[.,][0-9]*)?|[.,][0-9]+)' : undefined}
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
      {!state.paused && me.falseStartUntil && (phase === 'read' || phase === 'buzz') ? (
        <Blocked until={me.falseStartUntil} offset={offset} />
      ) : (
        (can('buzz') || can('falseStart')) && (
          <Buzzer send={send} connected={connected} early={can('falseStart')} key={state.turn} />
        )
      )}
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
      {can('open') && (
        <button
          className={state.settings.autoOpen ? 'secondary' : 'primary big'}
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

function Blocked({ until, offset }: { until: number; offset: number }) {
  const seconds = useSeconds(until, offset)
  return (
    <button className="buzz-control blocked-buzz" disabled>
      Фальстарт · {seconds} с
    </button>
  )
}

function Buzzer({ send, connected, early }: Pick<RoomProps, 'send' | 'connected'> & { early: boolean }) {
  const action = early ? 'falseStart' : 'buzz'
  const [pressed, press] = useState(false)
  useEffect(() => {
    function key(e: KeyboardEvent) {
      if (
        e.defaultPrevented ||
        e.code !== 'Space' ||
        e.repeat ||
        e.altKey ||
        e.ctrlKey ||
        e.metaKey ||
        !connected ||
        document.querySelector('dialog[open],.activity:not([hidden])') ||
        (e.target as HTMLElement)?.closest(
          'input,textarea,select,button:not(.buzz-control),audio,video,summary,[contenteditable]',
        )
      )
        return
      e.preventDefault()
      send(action)
      press(true)
    }
    window.addEventListener('keydown', key)
    return () => window.removeEventListener('keydown', key)
  }, [send, connected, action])
  return (
    <button
      className={'buzz-control ' + (early ? 'early-buzz' : 'buzz')}
      ref={preventBuzzClick}
      disabled={!connected}
      onPointerDown={(e) => {
        if (e.isPrimary && e.button === 0) {
          send(action)
          press(true)
        }
      }}
      onClick={(e) => {
        if (e.detail === 0) {
          send(action)
          press(true)
        }
      }}
    >
      <Zap fill="currentColor" />
      {pressed ? 'Отправлено…' : early ? 'Ждите рамку' : 'Ответить'}
      {!early && <kbd>Пробел</kbd>}
    </button>
  )
}
