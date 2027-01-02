import { StrictMode } from 'react'
import { act, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import ProtectedLayout from '../layout'
import LoginPage from '../../login/page'

const mocks = vi.hoisted(() => ({
  session: vi.fn(),
  signOut: vi.fn(),
  form: vi.fn(),
  replace: vi.fn(),
}))

vi.mock('next/navigation', () => ({
  usePathname: () => window.location.pathname,
  useRouter: () => ({ replace: mocks.replace }),
}))
vi.mock('@/lib/auth', () => ({
  usePravaraSession: mocks.session,
  usePravaraSignOut: () => mocks.signOut,
}))
vi.mock('@/components/sidebar', () => ({ Sidebar: () => null }))
vi.mock('@/components/mobile-nav', () => ({ MobileNav: () => null }))
vi.mock('@janua/nextjs', () => ({
  SignIn: (props: unknown) => {
    mocks.form(props)
    return <form aria-label="Sign in" />
  },
}))

const signedIn = { status: 'authenticated', data: { user: { id: 'reader' } } }
const signedOut = { status: 'unauthenticated', data: null }
const orders = <StrictMode><ProtectedLayout>Order list</ProtectedLayout></StrictMode>

describe('Protected entry', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    history.replaceState({}, '', '/orders?next=//example.invalid&redirectTo=/dashboard')
    mocks.session.mockReturnValue({ status: 'loading', data: null })
  })

  afterEach(() => {
    vi.useRealTimers()
    history.replaceState({}, '', '/')
  })

  it('reserves visible progress for a slow arrival and never shows the login form while checking', () => {
    vi.useFakeTimers()
    const view = render(orders)
    expect(screen.getByText('Checking your session…')).toHaveClass('sr-only')
    act(() => { vi.advanceTimersByTime(499) })
    expect(screen.queryByText('Opening orders…')).toBeNull()
    act(() => { vi.advanceTimersByTime(1) })
    expect(screen.getByText('Opening orders…')).toBeVisible()
    expect(mocks.form).not.toHaveBeenCalled()
    mocks.session.mockReturnValue(signedIn)
    view.rerender(<ProtectedLayout>Order list</ProtectedLayout>)
    expect(screen.queryByRole('status')).toBeNull()
    expect(screen.getByText('Order list')).toBeVisible()
  })

  it('opens Orders on an existing session without ever mounting the sign-in form', () => {
    const view = render(orders)
    expect(screen.getByRole('status')).toHaveTextContent(/checking/i)
    expect(screen.queryByText('Order list')).toBeNull()
    mocks.session.mockReturnValue(signedIn)
    view.rerender(<StrictMode><ProtectedLayout>Order list</ProtectedLayout></StrictMode>)
    expect(screen.getByText('Order list')).toBeVisible()
    expect(mocks.form).not.toHaveBeenCalled()
    expect(mocks.replace).not.toHaveBeenCalled()
  })

  it('keeps one native form on Orders with a fixed return path and no automatic redirect', () => {
    mocks.session.mockReturnValue(signedOut)
    const view = render(orders)
    const form = screen.getByRole('form')
    view.rerender(<StrictMode><ProtectedLayout>Order list</ProtectedLayout></StrictMode>)
    expect(screen.getByRole('form')).toBe(form)
    expect(mocks.form).toHaveBeenLastCalledWith(expect.objectContaining({
      redirectTo: '/orders',
      socialProviders: { google: false, github: false },
    }))
    expect(screen.queryByText('Order list')).toBeNull()
    expect(mocks.replace).not.toHaveBeenCalled()
    expect(mocks.signOut).not.toHaveBeenCalled()
  })

  it.each(['denied', 'unavailable'])('stops on a %s check and offers recovery', (problem) => {
    mocks.session.mockReturnValue({ ...signedOut, problem })
    render(orders)
    expect(screen.getByRole('alert')).toBeVisible()
    expect(!!screen.queryByRole('button', { name: 'Try again' })).toBe(problem === 'unavailable')
    expect(screen.queryByText('Order list')).toBeNull()
    expect(mocks.form).not.toHaveBeenCalled()
    expect(mocks.replace).not.toHaveBeenCalled()
    expect(mocks.signOut).not.toHaveBeenCalled()
    fireEvent.click(screen.getByRole('button', { name: 'Sign out' }))
    expect(mocks.signOut).toHaveBeenCalledTimes(1)
    expect(mocks.signOut).toHaveBeenCalledWith({ callbackUrl: '/orders' })
  })

  it('retains the ordinary login route for other protected screens', () => {
    history.replaceState({}, '', '/dashboard')
    mocks.session.mockReturnValue(signedOut)
    render(<ProtectedLayout>Dashboard</ProtectedLayout>)
    expect(mocks.replace).toHaveBeenCalledWith('/login')
    expect(mocks.form).not.toHaveBeenCalled()
  })

  it('renders no form on an authenticated visit to Login', () => {
    history.replaceState({}, '', '/login')
    const view = render(<LoginPage />)
    mocks.session.mockReturnValue(signedIn)
    view.rerender(<LoginPage />)
    expect(mocks.replace).toHaveBeenCalledWith('/dashboard')
    expect(mocks.form).not.toHaveBeenCalled()
  })

  it('keeps the fixed dashboard destination on ordinary sign-in', () => {
    history.replaceState({}, '', '/login?next=//example.invalid')
    mocks.session.mockReturnValue(signedOut)
    render(<LoginPage />)
    expect(mocks.form).toHaveBeenCalledWith(expect.objectContaining({ redirectTo: '/dashboard' }))
  })
})
