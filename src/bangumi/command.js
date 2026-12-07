/**
 * `#角色` / `#抽卡` — the one command that bypasses the agent and replies with a
 * random anime character straight from the local Bangumi index.
 *
 * Everything after the command is free text, parsed in any order:
 *
 *   #角色 主角 女 2018 8.5 长发 花泽香菜
 *   #角色 配角 2005-2015?          (year is one 4-digit number)
 *   #角色 男 >7 银发
 *
 * - role:   主角 / 配角 / 客串 (main / minor / cameo)
 * - gender: 男 / 女 / 无性别 (male / female / unknown)
 * - year:   4 digits → the anime's release year
 * - score:  0–10 float; bare number means ">= it", `=8.5` means exactly, and
 *           `>`, `<`, `>=`, `<=` are honoured
 * - tags:   every other space-separated word, fuzzy-matched against voice actor
 *           names and character attributes (属性/种族/职业/星座/兴趣/特技/发色 …)
 *
 * @module dsh-qq/bangumi-command
 */

const ROLES = {
  主角: '主角',
  配角: '配角',
  客串: '客串',
  main: '主角',
  minor: '配角',
  cameo: '客串',
}

const GENDERS = {
  男: '男',
  男性: '男',
  男生: '男',
  男角色: '男',
  male: '男',
  m: '男',
  女: '女',
  女性: '女',
  女生: '女',
  女角色: '女',
  female: '女',
  f: '女',
  无性别: '无',
  无性: '无',
  不明: '无',
  未知: '无',
  unknown: '无',
  none: '无',
}

const KINDS = {
  动漫: '动漫',
  动画: '动漫',
  動畫: '动漫',
  動漫: '动漫',
  番剧: '动漫',
  anime: '动漫',
  漫画: '漫画',
  漫畫: '漫画',
  manga: '漫画',
  小说: '小说',
  小說: '小说',
  轻小说: '小说',
  輕小說: '小说',
  novel: '小说',
  lightnovel: '小说',
  游戏: '游戏',
  遊戲: '游戏',
  game: '游戏',
  galgame: '游戏',
  vn: '游戏',
  acgn: 'acgn',
  二次元: 'acgn',
}

const SCORE_RE = /^(>=|<=|==|>|<|=)?\s*(\d+(?:\.\d+)?)\s*分?$/
const YEAR_RE = /^(19|20)\d{2}$/

/**
 * Parse a character-draw command.
 * @param {string} text
 * @returns {{ role: string, gender?: string, year?: number,
 *   score?: { op: string, value: number }, tags: string[], raw: string } | undefined}
 */
export function bangumiCommand(text) {
  const raw = String(text ?? '').trim()
  let match = /^[/#]+\s*(抽卡|角色|抽角色|随机角色|bangumi|random)(?=$|[\s，,、:：])(.*)$/i.exec(raw)
  if (!match) {
    // `#角色主角` (panel button without a space) also counts; other glued text does not.
    const glued = /^[/#]+\s*(抽卡|角色|抽角色|随机角色|bangumi|random)\s*(主角|配角|客串|main|minor|cameo)$/i.exec(raw)
    if (!glued) return undefined
    match = [raw, glued[1], glued[2]]
  }

  const filters = { role: 'any', kind: '动漫', tags: [], raw }
  const rest = match[2].trim()
  if (rest) {
    for (const token of rest.split(/[\s，,、:：]+/).filter(Boolean)) {
      const lower = token.toLowerCase()
      if (ROLES[lower] || ROLES[token]) {
        filters.role = ROLES[lower] ?? ROLES[token]
        continue
      }
      const gender = GENDERS[lower] ?? GENDERS[token]
      if (gender) {
        filters.gender = gender
        continue
      }
      const kind = KINDS[lower] ?? KINDS[token]
      if (kind) {
        filters.kind = kind
        continue
      }
      if (YEAR_RE.test(token)) {
        filters.year = Number(token)
        continue
      }
      const score = SCORE_RE.exec(token)
      if (score) {
        const value = Number(score[2])
        if (value >= 0 && value <= 10) {
          const op = score[1] === '==' ? '=' : (score[1] || '>=')
          filters.score = { op, value }
          continue
        }
      }
      filters.tags.push(token)
    }
  }
  return filters
}
