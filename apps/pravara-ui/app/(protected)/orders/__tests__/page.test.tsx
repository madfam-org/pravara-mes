import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { act, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import OrdersPage from '../page'

const mocks = vi.hoisted(() => ({ session: vi.fn(), signOut: vi.fn() }))
vi.mock('@/lib/auth', () => ({
  usePravaraSession: mocks.session,
  usePravaraSignOut: () => mocks.signOut,
}))

const fetchOrders = vi.fn()
const reader = { user: { id: 'reader', tenantId: 'workspace' }, accessToken: 'fixture' }
const order = {
  id: 'order-1', customer_name: 'Example order', priority: 2, status: 'received',
  created_at: '2026-01-01T00:00:00Z',
}

function showOrders(client = new QueryClient()) {
  return render(<QueryClientProvider client={client}><OrdersPage /></QueryClientProvider>)
}

function response(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), { status })
}

function expectNoReadings() {
  expect(screen.queryByText('Example order')).toBeNull()
  expect(screen.queryByText('No orders yet')).toBeNull()
  expect(screen.queryByRole('button', { name: /new order|create order/i })).toBeNull()
}

describe('Orders arrival', () => {
  beforeEach(() => {
    mocks.session.mockReturnValue({ data: reader })
    mocks.signOut.mockClear()
    vi.stubGlobal('fetch', fetchOrders.mockReset())
  })

  afterEach(() => {
    vi.unstubAllGlobals()
    vi.useRealTimers()
  })

  it('shows the requested records only after the authenticated read succeeds', async () => {
    fetchOrders.mockResolvedValueOnce(response({ data: [order], total: 1 }))
    showOrders()
    expect(screen.getByRole('status')).toHaveTextContent('Loading orders')
    expectNoReadings()
    expect(await screen.findByText('Example order')).toBeVisible()
    expect(fetchOrders).toHaveBeenCalledWith(expect.stringMatching(/\/v1\/orders$/),
      expect.objectContaining({ headers: expect.objectContaining({ Authorization: 'Bearer fixture' }) }))
  })

  it('never requests orders without a token', () => {
    mocks.session.mockReturnValue({ data: { ...reader, accessToken: '' } })
    showOrders()
    expect(screen.getByRole('alert')).toHaveTextContent(/expired/)
    expectNoReadings()
    expect(fetchOrders).not.toHaveBeenCalled()
  })

  it.each([401, 403])('hides even cached rows on HTTP %s and waits for explicit sign-out', async (status) => {
    const client = new QueryClient()
    client.setQueryData(['orders', 'list', 'workspace', 'reader'], [order])
    fetchOrders.mockResolvedValueOnce(response({ message: 'internal details' }, status))
    showOrders(client)
    expectNoReadings()
    const alert = await screen.findByRole('alert')
    expect(alert).toHaveTextContent(status === 401 ? /expired/ : /does not have access/)
    expect(alert).not.toHaveTextContent('internal details')
    expectNoReadings()
    expect(fetchOrders).toHaveBeenCalledTimes(1)
    expect(mocks.signOut).not.toHaveBeenCalled()
    fireEvent.click(screen.getByRole('button', { name: /sign out/i }))
    expect(mocks.signOut).toHaveBeenCalledWith({ callbackUrl: '/orders' })
  })

  it.each([{ data: null, total: 0 }, { data: [], total: 0 }])(
    'allows a verified empty list after a manual retry (%j)', async (empty) => {
      fetchOrders.mockResolvedValueOnce(response({}, 503)).mockResolvedValueOnce(response(empty))
      showOrders()
      expect(await screen.findByRole('alert')).toHaveTextContent(/could not be loaded/)
      expectNoReadings()
      expect(fetchOrders).toHaveBeenCalledTimes(1)
      fireEvent.click(screen.getByRole('button', { name: 'Try again' }))
      expect(await screen.findByText('No orders yet')).toBeVisible()
      expect(fetchOrders).toHaveBeenCalledTimes(2)
    })

  it.each([{}, { data: null }, { data: [], total: 3 }, { data: [null] }])(
    'does not treat an invalid list as empty (%j)', async (payload) => {
      fetchOrders.mockResolvedValueOnce(response(payload))
      showOrders()
      expect(await screen.findByRole('alert')).toHaveTextContent(/could not be loaded/)
      expectNoReadings()
    })

  it('aborts a stalled request and offers a retry', async () => {
    vi.useFakeTimers()
    fetchOrders.mockImplementationOnce((_, { signal }) => new Promise((_, reject) => {
      signal.addEventListener('abort', () => reject(new Error('timeout')))
    }))
    showOrders()
    await act(async () => { await vi.advanceTimersByTimeAsync(15_010) })
    expect(fetchOrders.mock.calls[0][1].signal.aborted).toBe(true)
    expect(screen.getByRole('button', { name: 'Try again' })).toBeEnabled()
    expectNoReadings()
  })
})
