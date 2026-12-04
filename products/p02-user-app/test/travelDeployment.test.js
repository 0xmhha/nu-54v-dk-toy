const {transformFileSync}=require('@babel/core');
const path=require('node:path');

test('places deployment is bound at bundle time and rejects insecure origins',()=>{
 const target=path.resolve(__dirname,'../src/travel/publicDeployment.ts');
 const compile=origin=>{
   const prior=process.env.NU54_P09_PUBLIC_ORIGIN;
   try{
     process.env.NU54_P09_PUBLIC_ORIGIN=origin;
     return transformFileSync(target,{configFile:path.resolve(__dirname,'../babel.config.js')}).code;
   }finally{
     if(prior===undefined) delete process.env.NU54_P09_PUBLIC_ORIGIN;
     else process.env.NU54_P09_PUBLIC_ORIGIN=prior;
   }
 };
 expect(compile('https://places.example')).toContain('https://places.example');
 expect(()=>compile('http://places.example')).toThrow('approved HTTPS public origin');
 expect(()=>compile('https://places.example/somepath')).toThrow('approved HTTPS public origin');
});

test('dev travel origin accepts HTTPS or loopback/emulator HTTP and rejects arbitrary cleartext origins',()=>{
 const target=path.resolve(__dirname,'../src/travel/publicDeployment.ts');
 const compileDev=origin=>{
   const priorDev=process.env.NU54_P09_DEV_ORIGIN;
   const priorPub=process.env.NU54_P09_PUBLIC_ORIGIN;
   try{
     delete process.env.NU54_P09_PUBLIC_ORIGIN;
     if(origin===undefined) delete process.env.NU54_P09_DEV_ORIGIN;
     else process.env.NU54_P09_DEV_ORIGIN=origin;
     return transformFileSync(target,{configFile:path.resolve(__dirname,'../babel.config.js')}).code;
   }finally{
     if(priorDev===undefined) delete process.env.NU54_P09_DEV_ORIGIN;
     else process.env.NU54_P09_DEV_ORIGIN=priorDev;
     if(priorPub===undefined) delete process.env.NU54_P09_PUBLIC_ORIGIN;
     else process.env.NU54_P09_PUBLIC_ORIGIN=priorPub;
   }
 };
 expect(compileDev(undefined).replace(/\s/g,'')).toContain('devTravelOrigin=""');
 expect(compileDev('http://10.0.2.2:8080')).toContain('http://10.0.2.2:8080');
 expect(compileDev('http://127.0.0.1:8080/')).toContain('http://127.0.0.1:8080');
 expect(compileDev('http://localhost:8080')).toContain('http://localhost:8080');
 expect(compileDev('https://demo.example:8443')).toContain('https://demo.example:8443');
 expect(()=>compileDev('http://evil.example:8080')).toThrow('NU54_P09_DEV_ORIGIN');
 expect(()=>compileDev('http://192.168.1.50:8080')).toThrow('NU54_P09_DEV_ORIGIN');
 expect(()=>compileDev('http://127.0.0.1:8080/somepath')).toThrow('NU54_P09_DEV_ORIGIN');
 expect(()=>compileDev('http://user@127.0.0.1:8080')).toThrow('NU54_P09_DEV_ORIGIN');
});

test('metro.config.js cacheVersion changes when NU54_P09_DEV_ORIGIN changes', () => {
  const loadMetroCacheVersion = devOriginValue => {
    const saved = {
      NU54_P09_DEV_ORIGIN: process.env.NU54_P09_DEV_ORIGIN,
      NU54_P09_PUBLIC_ORIGIN: process.env.NU54_P09_PUBLIC_ORIGIN,
      NU54_CUSTOMER_ORDER_BUILD: process.env.NU54_CUSTOMER_ORDER_BUILD,
      NU54_INSTALL_AUTHORITY_HEX: process.env.NU54_INSTALL_AUTHORITY_HEX,
    };
    try {
      delete process.env.NU54_P09_PUBLIC_ORIGIN;
      delete process.env.NU54_CUSTOMER_ORDER_BUILD;
      delete process.env.NU54_INSTALL_AUTHORITY_HEX;
      if (devOriginValue === undefined) delete process.env.NU54_P09_DEV_ORIGIN;
      else process.env.NU54_P09_DEV_ORIGIN = devOriginValue;
      jest.resetModules();
      return require('../metro.config.js').cacheVersion;
    } finally {
      for (const [key, value] of Object.entries(saved)) {
        if (value === undefined) delete process.env[key];
        else process.env[key] = value;
      }
      jest.resetModules();
    }
  };
  const unsetVersion = loadMetroCacheVersion(undefined);
  const loopbackVersion = loadMetroCacheVersion('http://127.0.0.1:8080');
  const httpsVersion = loadMetroCacheVersion('https://demo.example:8443');
  const normalizedVersion = loadMetroCacheVersion('https://demo.example:8443/');
  expect(loopbackVersion).not.toBe(unsetVersion);
  expect(httpsVersion).not.toBe(loopbackVersion);
  expect(httpsVersion).not.toBe(unsetVersion);
  expect(normalizedVersion).toBe(httpsVersion);
  expect(() => loadMetroCacheVersion('http://evil.example:8080')).toThrow('NU54_P09_DEV_ORIGIN');
});
