/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import type { PortraitModel } from '../types'

export function createPortraitModelCsv(
  models: readonly PortraitModel[]
): string {
  const header =
    'model_name,request_count,prompt_tokens,completion_tokens,unsplit_tokens,total_tokens,net_quota,gross_quota,refund_quota,gross_quota_share'
  const rows = models.map((model) => {
    // Model names are configurable and can be interpreted as formulas by spreadsheets.
    const name = /^[\t\r\n]|^\s*[=+@-]/.test(model.model_name)
      ? `'${model.model_name}`
      : model.model_name
    return [
      `"${name.replaceAll('"', '""')}"`,
      model.count,
      model.prompt_tokens,
      model.completion_tokens,
      model.unsplit_tokens,
      model.token_used,
      model.quota,
      model.gross_quota,
      model.refund_quota,
      model.quota_share,
    ].join(',')
  })
  return `\uFEFF${[header, ...rows].join('\r\n')}\r\n`
}
