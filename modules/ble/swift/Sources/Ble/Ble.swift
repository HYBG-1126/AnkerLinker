import CoreBluetooth
import Foundation

public func makeCentral() throws -> any Central {
    return CentralImpl()
}

/// One CBCentralManager driving several connections at once. All
/// CoreBluetooth work runs on one serial queue; the Events stream is a plain
/// AsyncThrowingStream that any thread may yield to.
final class CentralImpl: NSObject, Central, @unchecked Sendable {
    private let queue = DispatchQueue(label: "ankerlinker.ble")
    private let lock = NSLock()
    private var manager: CBCentralManager!
    private var continuation: AsyncThrowingStream<Event, Error>.Continuation?
    private var generation = 0

    private var known: [UUID: CBPeripheral] = [:]
    private var connections: [UUID: CBPeripheral] = [:]
    private var scanRequested = false
    private var scanServices: [CBUUID]?

    override init() {
        super.init()
        manager = CBCentralManager(
            delegate: self,
            queue: queue,
            options: [CBCentralManagerOptionShowPowerAlertKey: false]
        )
    }

    // MARK: - Events

    func events() -> AsyncThrowingStream<Event, Error> {
        let (stream, cont) = AsyncThrowingStream<Event, Error>.makeStream()
        lock.lock()
        generation += 1
        let gen = generation
        continuation?.finish()
        continuation = cont
        lock.unlock()
        cont.onTermination = { [weak self] _ in
            guard let self else { return }
            self.lock.lock()
            if self.generation == gen { self.continuation = nil }
            self.lock.unlock()
        }
        emit(stateEvent(manager.state))
        return stream
    }

    private func emit(_ event: Event) {
        lock.lock()
        let cont = continuation
        lock.unlock()
        cont?.yield(event)
    }

    private func stateEvent(_ state: CBManagerState) -> Event {
        return Event(kind: .kindState, state: Self.mapState(state), id: "", name: "", rssi: 0, charUUID: "", error: "")
    }

    private func failure(_ error: Error) -> Event {
        return Event(kind: .kindFailure, state: .stateUnknown, id: "", name: "", rssi: 0, charUUID: "", error: error.localizedDescription)
    }

    private static func mapState(_ state: CBManagerState) -> State {
        switch state {
        case .unknown: return .stateUnknown
        case .resetting: return .stateResetting
        case .unsupported: return .stateUnsupported
        case .unauthorized: return .stateUnauthorized
        case .poweredOff: return .statePoweredOff
        case .poweredOn: return .statePoweredOn
        @unknown default: return .stateUnknown
        }
    }

    // MARK: - Commands

    func scan(serviceUUID: String) throws {
        queue.sync {
            scanRequested = true
            scanServices = serviceUUID.isEmpty ? nil : [CBUUID(string: serviceUUID)]
            startScanIfPossible()
        }
    }

    func stopScan() throws {
        queue.sync {
            scanRequested = false
            manager.stopScan()
        }
    }

    func connect(id: String) throws {
        guard let uuid = UUID(uuidString: id) else {
            throw NSError(domain: "Ble", code: 1, userInfo: [NSLocalizedDescriptionKey: "无效的设备标识"])
        }
        try queue.sync {
            if let p = connections[uuid] {
                if p.state == .connected {
                    emit(connectedEvent(p))
                    return
                }
                if p.state == .connecting { return }
            }
            let peripheral = known[uuid] ?? manager.retrievePeripherals(withIdentifiers: [uuid]).first
            guard let peripheral else {
                throw NSError(domain: "Ble", code: 2, userInfo: [NSLocalizedDescriptionKey: "未找到该设备，请重新扫描"])
            }
            known[uuid] = peripheral
            connections[uuid] = peripheral
            peripheral.delegate = self
            manager.connect(peripheral, options: nil)
        }
    }

    func disconnect(id: String) throws {
        guard let uuid = UUID(uuidString: id) else { return }
        queue.sync {
            guard let p = connections[uuid] else { return }
            manager.cancelPeripheralConnection(p)
        }
    }

    func discoverServices(id: String) throws {
        try queue.sync {
            let p = try connectedPeripheral(id)
            p.discoverServices(nil)
        }
    }

    func discoverDetails(id: String, serviceUUID: String) throws {
        try queue.sync {
            let p = try connectedPeripheral(id)
            guard let service = p.services?.first(where: { $0.uuid.uuidString.caseInsensitiveCompare(serviceUUID) == .orderedSame }) else {
                throw NSError(domain: "Ble", code: 4, userInfo: [NSLocalizedDescriptionKey: "未找到服务 \(serviceUUID)"])
            }
            p.discoverCharacteristics(nil, for: service)
        }
    }

    func setNotify(id: String, serviceUUID: String, charUUID: String, enable: Bool) throws {
        try queue.sync {
            let (p, ch) = try characteristic(id, serviceUUID, charUUID)
            p.setNotifyValue(enable, for: ch)
        }
    }

    func write(id: String, serviceUUID: String, charUUID: String, data: Data, withResponse: Bool) throws {
        try queue.sync {
            let (p, ch) = try characteristic(id, serviceUUID, charUUID)
            p.writeValue(
                data,
                for: ch,
                type: withResponse ? .withResponse : .withoutResponse
            )
        }
    }

    func shutdown() throws {
        queue.sync {
            scanRequested = false
            manager.stopScan()
            for p in connections.values {
                manager.cancelPeripheralConnection(p)
            }
            connections.removeAll()
            lock.lock()
            let cont = continuation
            continuation = nil
            lock.unlock()
            cont?.finish()
        }
    }

    // MARK: - Helpers

    private func startScanIfPossible() {
        guard scanRequested, manager.state == .poweredOn else { return }
        manager.scanForPeripherals(withServices: scanServices, options: nil)
    }

    private func connectedPeripheral(_ id: String) throws -> CBPeripheral {
        guard let uuid = UUID(uuidString: id),
              let p = connections[uuid],
              p.state == .connected else {
            throw NSError(domain: "Ble", code: 3, userInfo: [NSLocalizedDescriptionKey: "设备未连接"])
        }
        return p
    }

    private func characteristic(_ id: String, _ serviceUUID: String, _ charUUID: String) throws -> (CBPeripheral, CBCharacteristic) {
        let p = try connectedPeripheral(id)
        guard let service = p.services?.first(where: { $0.uuid.uuidString.caseInsensitiveCompare(serviceUUID) == .orderedSame }),
              let ch = service.characteristics?.first(where: { $0.uuid.uuidString.caseInsensitiveCompare(charUUID) == .orderedSame }) else {
            throw NSError(domain: "Ble", code: 4, userInfo: [NSLocalizedDescriptionKey: "未找到特征值 \(charUUID)"])
        }
        return (p, ch)
    }

    private func connectedEvent(_ p: CBPeripheral) -> Event {
        return Event(kind: .kindConnected, state: .statePoweredOn, id: p.identifier.uuidString, name: p.name ?? "", rssi: 0, charUUID: "", error: "")
    }
}

// MARK: - CBCentralManagerDelegate

extension CentralImpl: CBCentralManagerDelegate {
    func centralManagerDidUpdateState(_ central: CBCentralManager) {
        emit(stateEvent(central.state))
        if central.state == .poweredOn {
            startScanIfPossible()
        }
    }

    func centralManager(
        _ central: CBCentralManager,
        didDiscover peripheral: CBPeripheral,
        advertisementData: [String: Any],
        rssi RSSI: NSNumber
    ) {
        known[peripheral.identifier] = peripheral
        let name = (advertisementData[CBAdvertisementDataLocalNameKey] as? String)
            ?? peripheral.name
            ?? ""
        emit(Event(
            kind: .kindDiscovered,
            state: .statePoweredOn,
            id: peripheral.identifier.uuidString,
            name: name,
            rssi: RSSI.intValue,
            charUUID: "",
            error: ""
        ))
    }

    func centralManager(_ central: CBCentralManager, didConnect peripheral: CBPeripheral) {
        connections[peripheral.identifier] = peripheral
        known[peripheral.identifier] = peripheral
        peripheral.delegate = self
        emit(connectedEvent(peripheral))
    }

    func centralManager(_ central: CBCentralManager, didFailToConnect peripheral: CBPeripheral, error: Error?) {
        connections.removeValue(forKey: peripheral.identifier)
        var e = failure(error ?? NSError(domain: "Ble", code: 5, userInfo: [NSLocalizedDescriptionKey: "连接失败"]))
        e.id = peripheral.identifier.uuidString
        emit(e)
    }

    func centralManager(_ central: CBCentralManager, didDisconnectPeripheral peripheral: CBPeripheral, error: Error?) {
        connections.removeValue(forKey: peripheral.identifier)
        emit(Event(
            kind: .kindDisconnected,
            state: Self.mapState(central.state),
            id: peripheral.identifier.uuidString,
            name: peripheral.name ?? "",
            rssi: 0,
            charUUID: "",
            error: error?.localizedDescription ?? ""
        ))
    }
}

// MARK: - CBPeripheralDelegate

extension CentralImpl: CBPeripheralDelegate {
    func peripheral(_ peripheral: CBPeripheral, didDiscoverServices error: Error?) {
        if let error {
            var e = failure(error)
            e.id = peripheral.identifier.uuidString
            emit(e)
            return
        }
        emit(Event(
            kind: .kindServices,
            state: .statePoweredOn,
            id: peripheral.identifier.uuidString,
            name: peripheral.name ?? "",
            rssi: 0,
            services: (peripheral.services ?? []).map { $0.uuid.uuidString },
            charUUID: "",
            error: ""
        ))
    }

    func peripheral(_ peripheral: CBPeripheral, didDiscoverCharacteristicsFor service: CBService, error: Error?) {
        if let error {
            var e = failure(error)
            e.id = peripheral.identifier.uuidString
            emit(e)
            return
        }
        let chars = (service.characteristics ?? []).map { ch in
            Characteristic(
                uuid: ch.uuid.uuidString,
                write: ch.properties.contains(.write),
                writeWithoutResponse: ch.properties.contains(.writeWithoutResponse),
                notify: ch.properties.contains(.notify) || ch.properties.contains(.indicate)
            )
        }
        emit(Event(
            kind: .kindDetails,
            state: .statePoweredOn,
            id: peripheral.identifier.uuidString,
            name: peripheral.name ?? "",
            rssi: 0,
            services: [service.uuid.uuidString],
            characteristics: chars,
            charUUID: "",
            error: ""
        ))
    }

    func peripheral(_ peripheral: CBPeripheral, didUpdateValueFor characteristic: CBCharacteristic, error: Error?) {
        if let error {
            var e = failure(error)
            e.id = peripheral.identifier.uuidString
            e.charUUID = characteristic.uuid.uuidString
            emit(e)
            return
        }
        emit(Event(
            kind: .kindNotification,
            state: .statePoweredOn,
            id: peripheral.identifier.uuidString,
            name: peripheral.name ?? "",
            rssi: 0,
            charUUID: characteristic.uuid.uuidString,
            data: characteristic.value ?? Data(),
            error: ""
        ))
    }

    func peripheral(_ peripheral: CBPeripheral, didWriteValueFor characteristic: CBCharacteristic, error: Error?) {
        if let error {
            var e = failure(error)
            e.id = peripheral.identifier.uuidString
            e.charUUID = characteristic.uuid.uuidString
            emit(e)
            return
        }
        emit(Event(
            kind: .kindWritten,
            state: .statePoweredOn,
            id: peripheral.identifier.uuidString,
            name: peripheral.name ?? "",
            rssi: 0,
            charUUID: characteristic.uuid.uuidString,
            error: ""
        ))
    }

    func peripheral(_ peripheral: CBPeripheral, didUpdateNotificationStateFor characteristic: CBCharacteristic, error: Error?) {
        guard let error else { return }
        var e = failure(error)
        e.id = peripheral.identifier.uuidString
        e.charUUID = characteristic.uuid.uuidString
        emit(e)
    }
}
