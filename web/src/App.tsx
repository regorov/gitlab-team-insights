import { Route, Routes } from 'react-router-dom';
import AppLayout from './layout/AppLayout';
import OverviewPage from './pages/Overview';
import PeoplePage from './pages/People';
import ProjectsPage from './pages/Projects';
import SettingsPage from './pages/Settings';
import PersonDetailsPage from './pages/PersonDetails';
import ProjectDetailsPage from './pages/ProjectDetails';
import ReportsPage from './pages/Reports';
import ReportsJiraPage from './pages/ReportsJira';
import ReportsConfluencePage from './pages/ReportsConfluence';
import TeamsPage from './pages/Teams';

export default function App() {
  return (
    <AppLayout>
      <Routes>
        <Route path="/" element={<OverviewPage />} />
        <Route path="/people" element={<PeoplePage />} />
        <Route path="/people/:personId" element={<PersonDetailsPage />} />
        <Route path="/projects" element={<ProjectsPage />} />
        <Route path="/projects/:projectId" element={<ProjectDetailsPage />} />
        <Route path="/reports" element={<ReportsPage />} />
        <Route path="/reports/jira" element={<ReportsJiraPage />} />
        <Route path="/reports/confluence" element={<ReportsConfluencePage />} />
        <Route path="/teams" element={<TeamsPage />} />
        <Route path="/settings" element={<SettingsPage />} />
      </Routes>
    </AppLayout>
  );
}
