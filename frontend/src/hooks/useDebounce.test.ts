import { act, renderHook } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { useDebounce } from './useDebounce'

describe('useDebounce', () => {
  beforeEach(() => {
    vi.useFakeTimers()
  })
  afterEach(() => {
    vi.useRealTimers()
  })

  it('only emits the last value once input settles', () => {
    const { result, rerender } = renderHook(({ value }) => useDebounce(value, 300), {
      initialProps: { value: 'k' },
    })

    rerender({ value: 'ko' })
    act(() => {
      vi.advanceTimersByTime(200)
    })
    rerender({ value: 'kop' })
    act(() => {
      vi.advanceTimersByTime(200)
    })
    expect(result.current).toBe('k')

    act(() => {
      vi.advanceTimersByTime(100)
    })
    expect(result.current).toBe('kop')
  })
})
