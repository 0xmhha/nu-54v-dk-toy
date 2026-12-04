const path = require('path');
const {approvedOrigin} = require('./build-tools/public-travel-origin');
const {devOrigin} = require('./build-tools/dev-travel-origin');
const {customerOrderBuild} = require('./build-tools/customer-order-build');
const {enrollmentAuthorities} = require('./build-tools/enrollment-authority');
const {simV2BridgeOrigin} = require('./build-tools/sim-v2-bridge-origin');
const {getDefaultConfig, mergeConfig} = require('@react-native/metro-config');

// Monorepo: let Metro see the workspace root so @nu54/protocol resolves ([N25]).
const workspaceRoot = path.resolve(__dirname, '../..');

const config = {
  // A bundle made for one set of bound values is never reused for another.
  cacheVersion: `p09:${approvedOrigin(process.env.NU54_P09_PUBLIC_ORIGIN)}|p09-dev:${devOrigin(process.env.NU54_P09_DEV_ORIGIN)}` +
    `|order:${JSON.stringify(customerOrderBuild(process.env.NU54_CUSTOMER_ORDER_BUILD))}` +
    `|authority:${enrollmentAuthorities(process.env.NU54_INSTALL_AUTHORITY_HEX)?.join(',') ?? ''}` +
    `|sim-v2:${simV2BridgeOrigin(process.env.NU54_SIM_V2_BRIDGE_URL)}`,
  watchFolders: [workspaceRoot],
  resolver: {
    // Workspace packages can have different peer-resolution trees. React hooks
    // and the renderer must always resolve from the app's single installation.
    resolveRequest(context, moduleName, platform) {
      if (moduleName === 'react' || moduleName.startsWith('react/') ||
          moduleName === 'react-native' || moduleName.startsWith('react-native/')) {
        // Resolve as if the app asked, so package exports (react-native/asset-registry) still apply.
        return context.resolveRequest({...context, originModulePath: path.join(__dirname, 'index.js')}, moduleName, platform);
      }
      return context.resolveRequest(context, moduleName, platform);
    },
    nodeModulesPaths: [
      path.resolve(__dirname, 'node_modules'),
      path.resolve(workspaceRoot, 'node_modules'),
    ],
  },
};

module.exports = mergeConfig(getDefaultConfig(__dirname), config);
