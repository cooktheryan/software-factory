import { NavLink, useLocation, Outlet } from 'react-router'
import {
  Page,
  Masthead,
  MastheadBrand,
  MastheadMain,
  MastheadContent,
  PageSidebar,
  PageSidebarBody,
  Nav,
  NavList,
  NavItem,
  NavGroup,
  Content,
  Toolbar,
  ToolbarContent,
  ToolbarItem,
  Button,
  Flex,
  FlexItem,
} from '@patternfly/react-core'
import { MoonIcon, SunIcon } from '@patternfly/react-icons'
import { useTheme } from '../lib/theme'
import logo from '../assets/red-hat-logo.svg'

function Brand() {
  return (
    <Flex alignItems={{ default: 'alignItemsCenter' }} gap={{ default: 'gapSm' }}>
      <FlexItem>
        <img src={logo} alt="Red Hat" style={{ height: 24 }} />
      </FlexItem>
      <FlexItem>
        <Content component="p" style={{ fontWeight: 700, margin: 0 }}>
          Software Factory
        </Content>
        <Content component="small" style={{ opacity: 0.8 }}>
          OpenShift Service on AWS
        </Content>
      </FlexItem>
    </Flex>
  )
}

export function AppShell() {
  const { theme, toggle } = useTheme()
  const { pathname } = useLocation()
  const isActive = (p: string) => pathname === p || pathname.startsWith(p + '/')

  const nav = (
    <Nav>
      <NavList>
        <NavGroup title="Core platform">
          <NavItem isActive={pathname === '/'}><NavLink to="/">Overview</NavLink></NavItem>
          <NavItem isActive={isActive('/factories')}><NavLink to="/factories">Factories</NavLink></NavItem>
          <NavItem><NavLink to="/search">Search</NavLink></NavItem>
        </NavGroup>
        <NavGroup title="Workloads">
          <NavItem isActive={isActive('/factories')}><NavLink to="/factories">Factories</NavLink></NavItem>
          <NavItem><NavLink to="/runs">FactoryRuns</NavLink></NavItem>
          <NavItem><NavLink to="/runners">Runners</NavLink></NavItem>
        </NavGroup>
        <NavGroup title="Ecosystem">
          <NavItem><NavLink to="/catalog">Software Catalog</NavLink></NavItem>
        </NavGroup>
      </NavList>
    </Nav>
  )

  const header = (
    <Masthead>
      <MastheadMain><MastheadBrand><Brand /></MastheadBrand></MastheadMain>
      <MastheadContent>
        <Toolbar style={{ width: '100%' }}>
          <ToolbarContent>
            <ToolbarItem align={{ default: 'alignEnd' }}>
              <Button variant="plain" aria-label={`Switch to ${theme === 'dark' ? 'light' : 'dark'} theme`} onClick={toggle}>
                {theme === 'dark' ? <SunIcon /> : <MoonIcon />}
              </Button>
            </ToolbarItem>
            <ToolbarItem><Button variant="plain" aria-label="Help">?</Button></ToolbarItem>
          </ToolbarContent>
        </Toolbar>
      </MastheadContent>
    </Masthead>
  )

  const sidebar = (
    <PageSidebar>
      <PageSidebarBody>{nav}</PageSidebarBody>
    </PageSidebar>
  )

  return (
    <Page masthead={header} sidebar={sidebar} isManagedSidebar defaultManagedSidebarIsOpen>
      <Outlet />
    </Page>
  )
}
