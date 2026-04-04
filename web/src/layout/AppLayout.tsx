import { useState } from 'react';
import {
  AppShell,
  Burger,
  Group,
  NavLink,
  ScrollArea,
  Text,
  rem,
  Anchor,
} from '@mantine/core';
import { Link, useLocation } from 'react-router-dom';
import {
  IconGauge,
  IconUsers,
  IconUser,
  IconFolders,
  IconSettings,
  IconFileAnalytics,
  IconUsersGroup,
} from '@tabler/icons-react';
import ColorSchemeToggle from '../components/ColorSchemeToggle';

const navItems = [
  { label: 'Overview', to: '/', icon: IconGauge },
  { label: 'People', to: '/people', icon: IconUsers },
  { label: 'Projects', to: '/projects', icon: IconFolders },
  { label: 'Reports (GitLab)', to: '/reports', icon: IconFileAnalytics },
  { label: 'Reports (Jira)', to: '/reports/jira', icon: IconFileAnalytics },
  { label: 'Reports (Confluence)', to: '/reports/confluence', icon: IconFileAnalytics },
  { label: 'Teams', to: '/teams', icon: IconUsersGroup },
  { label: 'Settings', to: '/settings', icon: IconSettings },
];

interface Props {
  children: React.ReactNode;
}

export default function AppLayout({ children }: Props) {
  const [opened, setOpened] = useState(false);
  const location = useLocation();

  return (
    <AppShell
      header={{ height: 60 }}
      navbar={{
        width: 240,
        breakpoint: 'sm',
        collapsed: { mobile: !opened },
      }}
      padding="lg"
    >
      <AppShell.Header>
        <Group h="100%" px="md" justify="space-between">
          <Group>
            <Burger opened={opened} onClick={() => setOpened((o) => !o)} hiddenFrom="sm" size="sm" />
            <Text fw={600}>GitLab Team Insights</Text>
          </Group>
          <Group gap="xs">
            <ColorSchemeToggle />
            <Anchor component={Link} to="/settings" size="sm">
              Settings
            </Anchor>
          </Group>
        </Group>
      </AppShell.Header>
      <AppShell.Navbar p="md">
        <AppShell.Section grow component={ScrollArea}>
          {navItems.map((item) => {
            const isActive =
              location.pathname === item.to || location.pathname.startsWith(`${item.to}/`);
            return (
              <NavLink
                key={item.to}
                component={Link}
                to={item.to}
                label={item.label}
                leftSection={<item.icon style={{ width: rem(16), height: rem(16) }} />}
                active={isActive}
                onClick={() => setOpened(false)}
              />
            );
          })}
        </AppShell.Section>
        <AppShell.Section>
          <Group gap="xs" align="center">
            <IconUser size={18} />
            <Text size="sm" c="dimmed">
              Admin
            </Text>
          </Group>
        </AppShell.Section>
      </AppShell.Navbar>
      <AppShell.Main>{children}</AppShell.Main>
    </AppShell>
  );
}
