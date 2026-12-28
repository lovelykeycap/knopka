import { useEffect, useRef, type ReactNode } from 'react'
import { CircleHelp, Layers3, Volume2, VolumeX, X, TriangleAlert } from 'lucide-react'
import type { Pack } from './types'

export function Brand() {
  return (
    <div className="brand">
      <img src="/mark.svg" alt="" width="43" height="43" />
      Кнопка
    </div>
  )
}
export function SoundButton({ sound, toggle }: { sound: boolean; toggle: () => void }) {
  const label = sound ? 'Выключить звук' : 'Включить звук'
  return (
    <button className="icon" title={label} aria-label={label} onClick={toggle}>
      {sound ? <Volume2 /> : <VolumeX />}
    </button>
  )
}
export function HelpButton({ open }: { open: () => void }) {
  return (
    <button className="plain" onClick={open}>
      <CircleHelp size={20} />
      Как играть
    </button>
  )
}
export function Modal({ title, children, close }: { title: string; children: ReactNode; close: () => void }) {
  const dialog = useRef<HTMLDialogElement>(null)
  useEffect(() => {
    const d = dialog.current!
    d.showModal()
    return () => d.close()
  }, [])
  return (
    <dialog
      ref={dialog}
      onCancel={close}
      aria-labelledby="modal-heading"
      onClick={(e) => {
        if (e.target === dialog.current) close()
      }}
    >
      <div className="dialog-content">
        <div className="spread">
          <h2 id="modal-heading">{title}</h2>
          <button aria-label="Закрыть" className="icon" onClick={close}>
            <X />
          </button>
        </div>
        {children}
      </div>
    </dialog>
  )
}

export function Help() {
  return (
    <ol className="help">
      <li>
        <b>Подключитесь к одной сети</b>Компьютер с запущенной «Кнопкой» и телефоны друзей должны видеть друг
        друга в локальной сети. Подойдёт домашний Wi-Fi.
      </li>
      <li>
        <b>Создайте комнату</b>Укажите имя и выберите файл .siq или запустите демопак. Ведущий управляет игрой
        и проверяет ответы. Если все хотят отвечать, включите «Ведущий тоже играет» в правилах до старта.
        Можно потренироваться одному.
      </li>
      <li>
        <b>Пригласите друзей</b>Покажите QR-код или отправьте ссылку. Если у друзей уже открыта «Кнопка» с
        этого компьютера, достаточно четырёх цифр. В меню ведущего можно открыть табло для общего экрана.
      </li>
      <li>
        <b>Выберите тему и цену</b>Дождитесь рамки по краю экрана. Нажмите «Ответить» или пробел. Право ответа
        получает первый нажавший. При фальстарте ваша кнопка на несколько секунд заблокируется. Отвечайте
        вслух или напишите ответ. Если видите варианты, выберите один. На картинке коснитесь нужного места и
        нажмите «Отправить точку». В финале сделайте тайную ставку.
      </li>
      <li>
        <b>Не закрывайте сервер</b>Если телефон уснул, откройте ссылку в том же браузере. Если соединения нет,
        проверьте адрес, разрешение на входящие подключения и отключите изоляцию клиентов на роутере.
      </li>
    </ol>
  )
}

export function count(n: number, forms: string[]) {
  const k = n % 100,
    i = n % 10
  return n + ' ' + forms[k >= 11 && k <= 14 ? 2 : i === 1 ? 0 : i >= 2 && i <= 4 ? 1 : 2]
}
export function packDetails(p: Pack) {
  return (
    count(p.rounds, ['раунд', 'раунда', 'раундов']) +
    ' · ' +
    count(p.questions, ['вопрос', 'вопроса', 'вопросов'])
  )
}
export function PackTitle({ pack, code }: { pack: Pack; code?: string }) {
  return (
    <div className="pack-title">
      {code && pack.logo ? (
        <img
          className="cover"
          alt="Обложка пака"
          src={'/api/rooms/' + code + '/media/' + encodeURIComponent(pack.logo)}
        />
      ) : (
        <Layers3 />
      )}
      <div>
        <strong>
          {pack.name} {pack.restriction && <span className="restriction">{pack.restriction}</span>}
        </strong>
        <small>
          {packDetails(pack)}
          {pack.author ? ' · ' + pack.author : ''}
        </small>
      </div>
    </div>
  )
}
export function Warnings({ pack }: { pack: Pack }) {
  return pack.warnings?.length ? (
    <details className="warnings">
      <summary>
        <TriangleAlert size={16} /> При проверке пака есть замечания ({pack.warnings.length})
      </summary>
      <ul>
        {pack.warnings.map((w, i) => (
          <li key={i}>{w}</li>
        ))}
      </ul>
    </details>
  ) : null
}
export function Avatar({ name }: { name: string }) {
  const hue = [...name].reduce((n, c) => n + c.charCodeAt(0), 0) % 6
  return (
    <span aria-hidden className={'avatar a' + hue}>
      {[...name][0]?.toUpperCase()}
    </span>
  )
}
export function score(n: number) {
  return n.toLocaleString('ru-RU')
}
