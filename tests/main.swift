import Foundation
func expect(_ okay:Bool,_ name:String){if !okay {fatalError(name)};print("PASS",name)}
let key=Engine.name
let cli="/sdk/emulator/qemu/darwin-aarch64/qemu-system-aarch64"
func proc(_ opts:String,_ mode:String="w",name:String=Engine.name) -> Machine {Engine.owner(pid:110,access:mode,args:"Thu Dec 24 09:30:00 2026 "+cli+" -avd "+name+" "+opts,path:cli,stamp:"stamp")}
expect(proc("-cores 4").visibleAndWritable,"ordinary writable window")
expect(!proc("-no-window -no-snapshot -read-only","r").visibleAndWritable,"no second copy for a headless read-only instance")
expect(!proc("-read-only").visibleAndWritable,"read-only argument")
expect(!proc("-no-window").visibleAndWritable,"headless owner")
expect(!proc("-qt-hide-window").visibleAndWritable,"Android Studio embedded window")
expect(!proc("","r").visibleAndWritable,"read lock detection")
expect(!proc("",name:"Other_Phone").owned,"do not touch other AVD")
expect(Engine.isLaunchActivity("com.openai.chatgpt/.MainActivity","com.openai.chatgpt"),"ChatGPT shortcut")
expect(Engine.isLaunchActivity("com.android.vending/com.google.android.finsky.activities.MainActivity","com.android.vending"),"Play Store shortcut")
expect(!Engine.isLaunchActivity("com.google.other/.MainActivity","com.android.vending"),"reject mismatched package")
let t=Date();let test=Shell.run("/bin/sleep",["2"],seconds:0.15)
expect(!test.success && Date().timeIntervalSince(t)<1.3,"bounded query")
let other="AndroidPad_2"
func secondary(_ id:String)->Machine {
    Engine.owner(pid:111,access:"w",args:cli+" -avd "+id+" -cores 4",path:cli,stamp:"two",expected:other)
}
expect(secondary(other).visibleAndWritable,"second AVD can run independently")
expect(!secondary(key).owned,"second AVD rejects first")
expect(!proc("",name:other).owned,"first AVD rejects second")
expect(!secondary("AndroidPad_20").owned,"exact AVD match even when one name prefixes another")
expect(Engine().disk != Engine(id:other).disk,"separate disk paths")
