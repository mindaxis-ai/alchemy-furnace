import { cleanup, render } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { BaguaFurnaceFire } from './bagua-furnace-fire'

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

it.each([
  { before: 0.35, after: 0.35 },
  { before: 0, after: 1 },
])('keeps the painted canvas as hover changes intensity from $before to $after', ({ before, after }) => {
  const setTransform = vi.fn()
  vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue(
    { setTransform } as unknown as CanvasRenderingContext2D,
  )
  vi.stubGlobal('ResizeObserver', class {
    observe() {}
    disconnect() {}
  })
  const requestFrame = vi.fn(() => 1)
  vi.stubGlobal('requestAnimationFrame', requestFrame)
  vi.stubGlobal('cancelAnimationFrame', vi.fn())

  const windows = [{ id: 'center', x: 50, width: 10, top: 50, height: 10, phase: 0 }]
  const props = { windows, pixelRatio: 2, paused: false }
  const { rerender } = render(
    <BaguaFurnaceFire {...props} intensity={before} budget={{ particles: 280, glow: true }} />,
  )
  rerender(<BaguaFurnaceFire {...props} intensity={after} budget={{ particles: 280, glow: true }} />)
  rerender(<BaguaFurnaceFire {...props} intensity={before} budget={{ particles: 280, glow: true }} />)

  expect(setTransform).toHaveBeenCalledTimes(1)
  expect(requestFrame).toHaveBeenCalledTimes(1)
})
