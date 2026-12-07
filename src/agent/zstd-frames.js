/**
 * Minimal Zstandard frame handling for the session repair path.
 *
 * DSH stores a session as a concatenated-frame `.jsonl.zstd` container where
 * every append is its own frame. Node's `zstdDecompressSync` only decodes the
 * first frame, so this module walks the structural frame headers (same layout
 * the persistence backend uses) and decodes each frame on its own.
 *
 * @module dsh-qq/zstd-frames
 */

import { constants, zstdCompressSync, zstdDecompressSync } from 'node:zlib'

const ZSTD_MAGIC = 0xFD2FB528
const CHECKSUM = { params: { [constants.ZSTD_c_checksumFlag]: 1 } }

/**
 * Locate complete frames without decoding them.
 * @param {Buffer} buffer - container bytes.
 * @returns {{ frames: { start: number, end: number }[], tornStart?: number }}
 */
export function scanFrames(buffer) {
  const frames = []
  let offset = 0
  while (offset < buffer.length) {
    const start = offset
    if (buffer.length - offset < 4) return { frames, tornStart: start }
    if (buffer.readUInt32LE(offset) !== ZSTD_MAGIC) throw new Error(`invalid frame magic at byte ${offset}`)
    offset += 4
    if (offset === buffer.length) return { frames, tornStart: start }

    const descriptor = buffer.readUInt8(offset)
    offset += 1
    if ((descriptor & 0x18) !== 0) throw new Error('reserved frame-header bit')

    const contentSizeFlag = descriptor >>> 6
    const singleSegment = (descriptor & 0x20) !== 0
    const checksum = (descriptor & 0x04) !== 0
    const dictionaryFlag = descriptor & 0x03
    const dictionaryBytes = dictionaryFlag === 3 ? 4 : dictionaryFlag
    const contentSizeBytes = contentSizeFlag === 0 ? (singleSegment ? 1 : 0) : 1 << contentSizeFlag
    const remainingHeaderBytes = (singleSegment ? 0 : 1) + dictionaryBytes + contentSizeBytes
    if (buffer.length - offset < remainingHeaderBytes) return { frames, tornStart: start }
    offset += remainingHeaderBytes

    for (;;) {
      if (buffer.length - offset < 3) return { frames, tornStart: start }
      const blockHeader = buffer.readUIntLE(offset, 3)
      offset += 3
      const lastBlock = (blockHeader & 1) !== 0
      const blockType = (blockHeader >>> 1) & 0x03
      const blockSize = blockHeader >>> 3
      if (blockType === 0x03) throw new Error('reserved block type')
      const payloadBytes = blockType === 0x01 ? 1 : blockSize
      if (buffer.length - offset < payloadBytes) return { frames, tornStart: start }
      offset += payloadBytes
      if (lastBlock) break
    }

    if (checksum) {
      if (buffer.length - offset < 4) return { frames, tornStart: start }
      offset += 4
    }
    frames.push({ start, end: offset })
  }
  return { frames }
}

/** Decode every complete frame, dropping an interrupted final frame. */
export function decodeFrames(buffer) {
  const { frames } = scanFrames(buffer)
  return frames.map(frame => zstdDecompressSync(buffer.subarray(frame.start, frame.end)).toString('utf8')).join('')
}

/** Encode one JSONL record as its own checksummed frame. */
export function encodeFrame(text) {
  return zstdCompressSync(Buffer.from(text, 'utf8'), CHECKSUM)
}
