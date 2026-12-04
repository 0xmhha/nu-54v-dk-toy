const {approvedOrigin, inlineTravelOrigin} = require('./build-tools/public-travel-origin');
const {devOrigin, inlineDevTravelOrigin} = require('./build-tools/dev-travel-origin');
const {customerOrderBuild, inlineCustomerOrderBuild} = require('./build-tools/customer-order-build');
const {enrollmentAuthorities, inlineEnrollmentAuthorities} = require('./build-tools/enrollment-authority');
const {simV2BridgeOrigin, inlineSimV2BridgeOrigin} = require('./build-tools/sim-v2-bridge-origin');

module.exports = api => {
  const origin = api.cache.using(() => approvedOrigin(process.env.NU54_P09_PUBLIC_ORIGIN));
  const devTravel = api.cache.using(() => devOrigin(process.env.NU54_P09_DEV_ORIGIN));
  const build = JSON.parse(api.cache.using(() => JSON.stringify(customerOrderBuild(process.env.NU54_CUSTOMER_ORDER_BUILD))));
  const authorities = api.cache.using(() => enrollmentAuthorities(process.env.NU54_INSTALL_AUTHORITY_HEX)?.join(','))?.split(',');
  const simBridge = api.cache.using(() => simV2BridgeOrigin(process.env.NU54_SIM_V2_BRIDGE_URL));
  return {
    presets: ['module:@react-native/babel-preset'],
    plugins: [
      [inlineTravelOrigin, {origin}],
      [inlineDevTravelOrigin, {origin: devTravel}],
      [inlineCustomerOrderBuild, {build}],
      [inlineEnrollmentAuthorities, {authorities}],
      [inlineSimV2BridgeOrigin, {origin: simBridge}],
    ],
  };
};
