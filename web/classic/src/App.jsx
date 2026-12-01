/*
Copyright (C) 2025 QuantumNous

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

import React, {
  lazy,
  Suspense,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
} from 'react';
import {
  Route,
  Routes,
  useLocation,
  useNavigate,
  useParams,
} from 'react-router-dom';
import Loading from './components/common/ui/Loading';
import User from './pages/User';
import IPBan from './pages/IPBan';
import RiskCenter from './pages/RiskCenter';
import {
  API,
  AUTH_FAILURE_EVENT,
  AuthRedirect,
  PrivateRoute,
  AdminRoute,
  RootRoute,
  setUserData,
  switchFrontendTheme,
  updateAPI,
} from './helpers';
import RegisterForm from './components/auth/RegisterForm';
import LoginForm from './components/auth/LoginForm';
import LoginFailed from './components/auth/LoginFailed';
import NotFound from './pages/NotFound';
import Forbidden from './pages/Forbidden';
import SystemInfo from './pages/SystemInfo';
import Setting from './pages/Setting';
import { StatusContext } from './context/Status';
import { UserContext } from './context/User';
import { useTranslation } from 'react-i18next';
import {
  FEATURE_UPDATE_FRONTEND_V2_DISMISSED,
  FEATURE_UPDATE_PROMPT_CHECKED_KEY,
  LOGIN_FEATURE_UPDATE_PROMPT_KEY,
} from './constants/common.constant';

import PasswordResetForm from './components/auth/PasswordResetForm';
import PasswordResetConfirm from './components/auth/PasswordResetConfirm';
import Channel from './pages/Channel';
import Token from './pages/Token';
import Redemption from './pages/Redemption';
import TopUp from './pages/TopUp';
import InviteRewards from './pages/InviteRewards';
import Log from './pages/Log';
import EmailLog from './pages/EmailLog';
import Chat from './pages/Chat';
import Chat2Link from './pages/Chat2Link';
import Midjourney from './pages/Midjourney';
import Pricing from './pages/Pricing';
import Loan from './pages/Loan';
import AdminLoan from './pages/AdminLoan';
import Task from './pages/Task';
import ModelPage from './pages/Model';
import ModelDeploymentPage from './pages/ModelDeployment';
import Playground from './pages/Playground';
import Subscription from './pages/Subscription';
import OAuth2Callback from './components/auth/OAuth2Callback';
import PersonalSetting from './components/settings/PersonalSetting';
import UpdateAnnouncementModal from './components/settings/personal/modals/UpdateAnnouncementModal';
import Setup from './pages/Setup';
import SetupCheck from './components/layout/SetupCheck';
import { isRouteModuleEnabled } from './helpers/navModules';

const Home = lazy(() => import('./pages/Home'));
const Dashboard = lazy(() => import('./pages/Dashboard'));
const About = lazy(() => import('./pages/About'));
const UserAgreement = lazy(() => import('./pages/UserAgreement'));
const PrivacyPolicy = lazy(() => import('./pages/PrivacyPolicy'));
const Rankings = lazy(() => import('./pages/Rankings'));

function DynamicOAuth2Callback() {
  const { provider } = useParams();
  return <OAuth2Callback type={provider} />;
}

function App() {
  const location = useLocation();
  const navigate = useNavigate();
  const { t } = useTranslation();
  const [statusState] = useContext(StatusContext);
  const [userState, userDispatch] = useContext(UserContext);
  const [showUpdateAnnouncement, setShowUpdateAnnouncement] = useState(false);
  const [announcementHasPassword, setAnnouncementHasPassword] = useState(true);
  const routeGuard = useCallback(
    (pathname, element) =>
      isRouteModuleEnabled(statusState?.status, pathname) ? (
        element
      ) : (
        <Forbidden />
      ),
    [statusState?.status],
  );

  // 获取模型广场权限配置
  const pricingRequireAuth = useMemo(() => {
    const headerNavModulesConfig = statusState?.status?.HeaderNavModules;
    if (headerNavModulesConfig) {
      try {
        const modules = JSON.parse(headerNavModulesConfig);

        // 处理向后兼容性：如果pricing是boolean，默认不需要登录
        if (typeof modules.pricing === 'boolean') {
          return false; // 默认不需要登录鉴权
        }

        // 如果是对象格式，使用requireAuth配置
        return modules.pricing?.requireAuth === true;
      } catch (error) {
        console.error('解析顶栏模块配置失败:', error);
        return false; // 默认不需要登录
      }
    }
    return false; // 默认不需要登录
  }, [statusState?.status?.HeaderNavModules]);

  const rankingsRequireAuth = useMemo(() => {
    const headerNavModulesConfig = statusState?.status?.HeaderNavModules;
    if (headerNavModulesConfig) {
      try {
        const modules = JSON.parse(headerNavModulesConfig);

        if (typeof modules.rankings === 'boolean') {
          return false;
        }

        return modules.rankings?.requireAuth === true;
      } catch (error) {
        console.error('解析顶栏模块配置失败:', error);
        return false;
      }
    }
    return false;
  }, [statusState?.status?.HeaderNavModules]);

  useEffect(() => {
    if (
      !userState?.user?.id ||
      sessionStorage.getItem(FEATURE_UPDATE_PROMPT_CHECKED_KEY) === '1'
    ) {
      return;
    }

    const shouldCheckPrompt =
      sessionStorage.getItem(LOGIN_FEATURE_UPDATE_PROMPT_KEY) === '1' ||
      userState?.user?.feature_update_v1 !==
        FEATURE_UPDATE_FRONTEND_V2_DISMISSED;
    if (!shouldCheckPrompt) {
      return;
    }

    sessionStorage.setItem(FEATURE_UPDATE_PROMPT_CHECKED_KEY, '1');
    sessionStorage.removeItem(LOGIN_FEATURE_UPDATE_PROMPT_KEY);

    let cancelled = false;
    (async () => {
      try {
        const res = await API.get('/api/user/self');
        const { success, data } = res.data;
        if (!success || !data || cancelled) {
          return;
        }

        userDispatch({ type: 'login', payload: data });
        setUserData(data);

        if (
          data.setup_completed === 'pending' ||
          data.feature_update_v1 === FEATURE_UPDATE_FRONTEND_V2_DISMISSED
        ) {
          return;
        }

        setAnnouncementHasPassword(data.has_password ?? true);
        setShowUpdateAnnouncement(true);
      } catch {
        // ignore and keep the current page flow
      }
    })();

    return () => {
      cancelled = true;
    };
  }, [userDispatch, userState?.user?.id]);

  useEffect(() => {
    const handleAuthFailure = (event) => {
      const detail = event?.detail;
      if (!detail) return;
      event.preventDefault();

      if (detail.variant === 'disabled') {
        userDispatch({ type: 'logout' });
        localStorage.removeItem('user');
        updateAPI();
        API.get('/api/user/logout', { skipErrorHandler: true }).catch(() => {});
      }

      if (location.pathname !== '/login-failed') {
        navigate('/login-failed', { replace: true });
      }
    };

    window.addEventListener(AUTH_FAILURE_EVENT, handleAuthFailure);
    return () => {
      window.removeEventListener(AUTH_FAILURE_EVENT, handleAuthFailure);
    };
  }, [location.pathname, navigate, userDispatch]);

  const handleDismissAnnouncement = async () => {
    setShowUpdateAnnouncement(false);
    try {
      await API.put('/api/user/self', {
        feature_update_v1: FEATURE_UPDATE_FRONTEND_V2_DISMISSED,
      });
      if (userState?.user) {
        const nextUser = {
          ...userState.user,
          feature_update_v1: FEATURE_UPDATE_FRONTEND_V2_DISMISSED,
        };
        userDispatch({ type: 'login', payload: nextUser });
        setUserData(nextUser);
      }
    } catch {
      // ignore
    }
  };

  return (
    <SetupCheck>
      <>
        <Routes>
          <Route
            path='/'
            element={routeGuard(
              '/',
              <Suspense fallback={<Loading></Loading>} key={location.pathname}>
                <Home />
              </Suspense>,
            )}
          />
          <Route
            path='/setup'
            element={
              <Suspense fallback={<Loading></Loading>} key={location.pathname}>
                <Setup />
              </Suspense>
            }
          />
          <Route path='/forbidden' element={<Forbidden />} />
          <Route
            path='/console/models'
            element={routeGuard(
              '/console/models',
              <AdminRoute>
                <ModelPage />
              </AdminRoute>,
            )}
          />
          <Route
            path='/console/deployment'
            element={routeGuard(
              '/console/deployment',
              <AdminRoute>
                <ModelDeploymentPage />
              </AdminRoute>,
            )}
          />
          <Route
            path='/console/subscription'
            element={routeGuard(
              '/console/subscription',
              <AdminRoute>
                <Subscription />
              </AdminRoute>,
            )}
          />
          <Route
            path='/console/channel'
            element={routeGuard(
              '/console/channel',
              <AdminRoute>
                <Channel />
              </AdminRoute>,
            )}
          />
          <Route
            path='/console/risk/*'
            element={routeGuard(
              '/console/risk',
              <AdminRoute>
                <Suspense
                  fallback={<Loading></Loading>}
                  key={location.pathname}
                >
                  <RiskCenter />
                </Suspense>
              </AdminRoute>,
            )}
          />
          <Route
            path='/console/token'
            element={routeGuard(
              '/console/token',
              <PrivateRoute>
                <Token />
              </PrivateRoute>,
            )}
          />
          <Route
            path='/console/playground'
            element={routeGuard(
              '/console/playground',
              <PrivateRoute>
                <Playground />
              </PrivateRoute>,
            )}
          />
          <Route
            path='/console/redemption'
            element={routeGuard(
              '/console/redemption',
              <AdminRoute>
                <Redemption />
              </AdminRoute>,
            )}
          />
          <Route
            path='/console/user'
            element={routeGuard(
              '/console/user',
              <AdminRoute>
                <User />
              </AdminRoute>,
            )}
          />
          <Route
            path='/console/loan'
            element={routeGuard(
              '/console/loan',
              <AdminRoute>
                <AdminLoan />
              </AdminRoute>,
            )}
          />
          <Route
            path='/console/ip_ban'
            element={routeGuard(
              '/console/ip_ban',
              <AdminRoute>
                <IPBan />
              </AdminRoute>,
            )}
          />
          <Route
            path='/user/reset'
            element={
              <Suspense fallback={<Loading></Loading>} key={location.pathname}>
                <PasswordResetConfirm />
              </Suspense>
            }
          />
          <Route
            path='/login'
            element={
              <Suspense fallback={<Loading></Loading>} key={location.pathname}>
                <AuthRedirect>
                  <LoginForm />
                </AuthRedirect>
              </Suspense>
            }
          />
          <Route
            path='/login-failed'
            element={
              <Suspense fallback={<Loading></Loading>} key={location.pathname}>
                <LoginFailed />
              </Suspense>
            }
          />
          <Route
            path='/register'
            element={
              <Suspense fallback={<Loading></Loading>} key={location.pathname}>
                <AuthRedirect>
                  <RegisterForm />
                </AuthRedirect>
              </Suspense>
            }
          />
          <Route
            path='/reset'
            element={
              <Suspense fallback={<Loading></Loading>} key={location.pathname}>
                <PasswordResetForm />
              </Suspense>
            }
          />
          <Route
            path='/oauth/github'
            element={
              <Suspense fallback={<Loading></Loading>} key={location.pathname}>
                <OAuth2Callback type='github'></OAuth2Callback>
              </Suspense>
            }
          />
          <Route
            path='/oauth/discord'
            element={
              <Suspense fallback={<Loading></Loading>} key={location.pathname}>
                <OAuth2Callback type='discord'></OAuth2Callback>
              </Suspense>
            }
          />
          <Route
            path='/oauth/oidc'
            element={
              <Suspense fallback={<Loading></Loading>}>
                <OAuth2Callback type='oidc'></OAuth2Callback>
              </Suspense>
            }
          />
          <Route
            path='/oauth/linuxdo'
            element={
              <Suspense fallback={<Loading></Loading>} key={location.pathname}>
                <OAuth2Callback type='linuxdo'></OAuth2Callback>
              </Suspense>
            }
          />
          <Route
            path='/oauth/:provider'
            element={
              <Suspense fallback={<Loading></Loading>} key={location.pathname}>
                <DynamicOAuth2Callback />
              </Suspense>
            }
          />
          <Route
            path='/console/setting'
            element={routeGuard(
              '/console/setting',
              <AdminRoute>
                <Suspense
                  fallback={<Loading></Loading>}
                  key={location.pathname}
                >
                  <Setting />
                </Suspense>
              </AdminRoute>,
            )}
          />
          <Route
            path='/console/system-info'
            element={routeGuard(
              '/console/system-info',
              <RootRoute>
                <Suspense
                  fallback={<Loading></Loading>}
                  key={location.pathname}
                >
                  <SystemInfo />
                </Suspense>
              </RootRoute>,
            )}
          />
          <Route
            path='/console/personal'
            element={routeGuard(
              '/console/personal',
              <PrivateRoute>
                <Suspense
                  fallback={<Loading></Loading>}
                  key={location.pathname}
                >
                  <PersonalSetting />
                </Suspense>
              </PrivateRoute>,
            )}
          />
          <Route
            path='/console/topup'
            element={routeGuard(
              '/console/topup',
              <PrivateRoute>
                <Suspense
                  fallback={<Loading></Loading>}
                  key={location.pathname}
                >
                  <TopUp />
                </Suspense>
              </PrivateRoute>,
            )}
          />
          <Route
            path='/console/invite'
            element={routeGuard(
              '/console/invite',
              <PrivateRoute>
                <Suspense
                  fallback={<Loading></Loading>}
                  key={location.pathname}
                >
                  <InviteRewards />
                </Suspense>
              </PrivateRoute>,
            )}
          />
          <Route
            path='/console/log'
            element={routeGuard(
              '/console/log',
              <PrivateRoute>
                <Log />
              </PrivateRoute>,
            )}
          />
          <Route
            path='/console/email-log'
            element={routeGuard(
              '/console/email-log',
              <AdminRoute>
                <EmailLog />
              </AdminRoute>,
            )}
          />
          <Route
            path='/console'
            element={routeGuard(
              '/console',
              <PrivateRoute>
                <Suspense
                  fallback={<Loading></Loading>}
                  key={location.pathname}
                >
                  <Dashboard />
                </Suspense>
              </PrivateRoute>,
            )}
          />
          <Route
            path='/console/midjourney'
            element={routeGuard(
              '/console/midjourney',
              <PrivateRoute>
                <Suspense
                  fallback={<Loading></Loading>}
                  key={location.pathname}
                >
                  <Midjourney />
                </Suspense>
              </PrivateRoute>,
            )}
          />
          <Route
            path='/console/task'
            element={routeGuard(
              '/console/task',
              <PrivateRoute>
                <Suspense
                  fallback={<Loading></Loading>}
                  key={location.pathname}
                >
                  <Task />
                </Suspense>
              </PrivateRoute>,
            )}
          />
          <Route
            path='/pricing'
            element={routeGuard(
              '/pricing',
              pricingRequireAuth ? (
                <PrivateRoute>
                  <Suspense
                    fallback={<Loading></Loading>}
                    key={location.pathname}
                  >
                    <Pricing />
                  </Suspense>
                </PrivateRoute>
              ) : (
                <Suspense
                  fallback={<Loading></Loading>}
                  key={location.pathname}
                >
                  <Pricing />
                </Suspense>
              ),
            )}
          />
          <Route
            path='/rankings'
            element={routeGuard(
              '/rankings',
              rankingsRequireAuth ? (
                <PrivateRoute>
                  <Suspense
                    fallback={<Loading></Loading>}
                    key={location.pathname}
                  >
                    <Rankings />
                  </Suspense>
                </PrivateRoute>
              ) : (
                <Suspense
                  fallback={<Loading></Loading>}
                  key={location.pathname}
                >
                  <Rankings />
                </Suspense>
              ),
            )}
          />
          <Route
            path='/loan'
            element={routeGuard(
              '/loan',
              <PrivateRoute>
                <Suspense
                  fallback={<Loading></Loading>}
                  key={location.pathname}
                >
                  <Loan />
                </Suspense>
              </PrivateRoute>,
            )}
          />
          <Route
            path='/about'
            element={routeGuard(
              '/about',
              <Suspense fallback={<Loading></Loading>} key={location.pathname}>
                <About />
              </Suspense>,
            )}
          />
          <Route
            path='/user-agreement'
            element={routeGuard(
              '/user-agreement',
              <Suspense fallback={<Loading></Loading>} key={location.pathname}>
                <UserAgreement />
              </Suspense>,
            )}
          />
          <Route
            path='/privacy-policy'
            element={routeGuard(
              '/privacy-policy',
              <Suspense fallback={<Loading></Loading>} key={location.pathname}>
                <PrivacyPolicy />
              </Suspense>,
            )}
          />
          <Route
            path='/console/chat/:id?'
            element={routeGuard(
              '/console/chat',
              <Suspense fallback={<Loading></Loading>} key={location.pathname}>
                <Chat />
              </Suspense>,
            )}
          />
          {/* 方便使用chat2link直接跳转聊天... */}
          <Route
            path='/chat2link'
            element={routeGuard(
              '/chat2link',
              <PrivateRoute>
                <Suspense
                  fallback={<Loading></Loading>}
                  key={location.pathname}
                >
                  <Chat2Link />
                </Suspense>
              </PrivateRoute>,
            )}
          />
          <Route path='*' element={<NotFound />} />
        </Routes>
        <UpdateAnnouncementModal
          t={t}
          visible={showUpdateAnnouncement}
          onClose={handleDismissAnnouncement}
          hasPassword={announcementHasPassword}
          onChangePassword={() =>
            navigate('/console/personal', {
              state: { openChangePasswordModal: true },
            })
          }
          onSwitchFrontend={() =>
            switchFrontendTheme(
              'default',
              t(
                '即将切换到新版现代化前端，并跳转到对应页面。如果新版前端没有保留本地登录状态，请重新登录。',
              ),
            )
          }
        />
      </>
    </SetupCheck>
  );
}

export default App;
