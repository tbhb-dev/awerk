import '@afakt/ui/styles.css'
import { AppShell, AppShellContent, AppShellHeader, AppShellLeftPanel, AppShellPanelButton } from '@afakt/ui/AppShell'
import { Outlet } from 'react-router'

export function Frame() {
  return (
    <AppShell>
      <AppShellHeader>
        <AppShellPanelButton panel="left" label="Navigation" />
        <img src="/awerk.svg" width="28" height="28" alt="" />
        <strong>awerk</strong>
      </AppShellHeader>
      <AppShellLeftPanel label="Navigation">
        <nav aria-label="Main" />
      </AppShellLeftPanel>
      <AppShellContent>
        <Outlet />
      </AppShellContent>
    </AppShell>
  )
}
